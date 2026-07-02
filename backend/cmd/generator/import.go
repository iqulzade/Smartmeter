package main

import (
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// Curated, embedded Turkish geography. No external data file — the seed is
// fully reproducible and committed with the code.
var seedCities = []struct {
	Name      string
	Region    string
	Districts []string
}{
	{"İstanbul", "Marmara", []string{"Kadıköy", "Beşiktaş", "Üsküdar", "Maltepe", "Şişli", "Bakırköy"}},
	{"Ankara", "İç Anadolu", []string{"Çankaya", "Keçiören", "Yenimahalle", "Mamak"}},
	{"İzmir", "Ege", []string{"Konak", "Bornova", "Karşıyaka", "Buca"}},
	{"Bursa", "Marmara", []string{"Nilüfer", "Osmangazi"}},
	{"Antalya", "Akdeniz", []string{"Muratpaşa", "Konyaaltı"}},
}

var siteNames = []string{
	"Yıldız", "Marmara", "Ege", "Çınar", "Lale", "Papatya", "Defne", "Akasya",
	"Zambak", "Meltem", "Güneş", "Deniz", "Palmiye", "Manolya", "Erguvan", "Mimoza",
}
var siteSuffixes = []string{"Konutları", "Sitesi", "Residence", "Evleri", "Yaşam", "Park"}
var manufacturers = []string{"Baylan", "Elster", "Makel", "Köhler", "Viko"}

// utilities to provision per building, with a per-15-minute baseline magnitude.
var utilities = []struct {
	Type     string
	Short    string
	Baseline float64
}{
	{"electricity", "E", 0.35},
	{"water", "W", 0.02},
	{"natural_gas", "G", 0.06},
}

// runImport seeds the asset hierarchy and assigns one building's meters to each
// individual user that has none yet.
func runImport(pg *sqlx.DB, siteLimit int, log *slog.Logger) error {
	if err := seedAssets(pg, siteLimit, log); err != nil {
		return err
	}
	assigned, err := assignMetersToUsers(pg, log)
	if err != nil {
		return err
	}
	log.Info("import: assigned buildings to users", slog.Int("users", assigned))
	return nil
}

// seedAssets inserts the curated city→district→site→building→meter hierarchy
// into Postgres (idempotent via external_ref). siteLimit controls how many sites.
func seedAssets(pg *sqlx.DB, siteLimit int, log *slog.Logger) error {
	if siteLimit <= 0 {
		siteLimit = 20
	}

	// 1) Cities + districts → flat list of (city, district) pairs.
	type pair struct {
		cityName, distName string
		distID             uuid.UUID
	}
	var pairs []pair
	var extCity, extDist int64

	for _, c := range seedCities {
		extCity++
		cityID, err := upsertReturningID(pg,
			`INSERT INTO cities (id, external_ref, name, region)
			 VALUES ($1,$2,$3,$4)
			 ON CONFLICT (external_ref) DO UPDATE SET name = EXCLUDED.name RETURNING id`,
			uuid.New(), extCity, c.Name, c.Region)
		if err != nil {
			return fmt.Errorf("import: upsert city %s: %w", c.Name, err)
		}
		for _, d := range c.Districts {
			extDist++
			distID, err := upsertReturningID(pg,
				`INSERT INTO districts (id, external_ref, city_id, name)
				 VALUES ($1,$2,$3,$4)
				 ON CONFLICT (external_ref) DO UPDATE SET name = EXCLUDED.name RETURNING id`,
				uuid.New(), extDist, cityID, d)
			if err != nil {
				return fmt.Errorf("import: upsert district %s: %w", d, err)
			}
			pairs = append(pairs, pair{c.Name, d, distID})
		}
	}

	// 2) Sites → buildings → meters.
	var extSite, extBldg, extMeter int64
	meterSeq := 0
	for i := 0; i < siteLimit; i++ {
		p := pairs[i%len(pairs)]
		extSite++
		siteName := fmt.Sprintf("%s %s", siteNames[i%len(siteNames)], siteSuffixes[i%len(siteSuffixes)])
		siteID, err := upsertReturningID(pg,
			`INSERT INTO sites (id, external_ref, district_id, name, city, district, site_type)
			 VALUES ($1,$2,$3,$4,$5,$6,'residential')
			 ON CONFLICT (external_ref) DO UPDATE SET name = EXCLUDED.name RETURNING id`,
			uuid.New(), extSite, p.distID, siteName, p.cityName, p.distName)
		if err != nil {
			return fmt.Errorf("import: upsert site %s: %w", siteName, err)
		}

		blocks := 2 + i%3 // 2..4 buildings per site
		for b := 0; b < blocks; b++ {
			extBldg++
			blockName := fmt.Sprintf("%c Blok", 'A'+b)
			bldgID, err := upsertReturningID(pg,
				`INSERT INTO buildings (id, external_ref, site_id, name, building_type, floor_count, unit_count, construction_year)
				 VALUES ($1,$2,$3,$4,'residential',$5,$6,$7)
				 ON CONFLICT (external_ref) DO UPDATE SET name = EXCLUDED.name RETURNING id`,
				uuid.New(), extBldg, siteID, blockName, 4+b, (4+b)*4, 2008+(int(extBldg)%15))
			if err != nil {
				return fmt.Errorf("import: upsert building %s: %w", blockName, err)
			}

			for _, u := range utilities {
				extMeter++
				meterSeq++
				serial := fmt.Sprintf("SM-%s-%06d", u.Short, meterSeq)
				baseline := u.Baseline * (0.7 + float64(extMeter%6)*0.12) // stable per-meter variety
				manufacturer := manufacturers[int(extMeter)%len(manufacturers)]
				if _, err := upsertReturningID(pg,
					`INSERT INTO meters (id, external_ref, building_id, site_id, serial_number, utility_type, installation_date, is_smart, manufacturer, baseline)
					 VALUES ($1,$2,$3,$4,$5,$6,$7,true,$8,$9)
					 ON CONFLICT (external_ref) DO UPDATE SET baseline = EXCLUDED.baseline RETURNING id`,
					uuid.New(), extMeter, bldgID, siteID, serial, u.Type, "2022-06-01", manufacturer, baseline); err != nil {
					return fmt.Errorf("import: upsert meter %s: %w", serial, err)
				}
			}
		}
	}

	log.Info("import: seeded asset hierarchy",
		slog.Int("cities", len(seedCities)), slog.Int("sites", siteLimit), slog.Int64("meters", extMeter))
	return nil
}

// assignMetersToUsers gives each individual user without meters all the meters
// of one unassigned building, so registered demo users immediately own meters.
func assignMetersToUsers(pg *sqlx.DB, log *slog.Logger) (int, error) {
	var userIDs []uuid.UUID
	if err := pg.Select(&userIDs,
		`SELECT u.id FROM users u
		 WHERE u.account_type = 'individual'
		   AND NOT EXISTS (SELECT 1 FROM meters m WHERE m.user_id = u.id)`); err != nil {
		return 0, fmt.Errorf("import: select users: %w", err)
	}

	count := 0
	for _, uid := range userIDs {
		var buildingID uuid.UUID
		err := pg.Get(&buildingID,
			`SELECT building_id FROM meters
			 WHERE user_id IS NULL AND building_id IS NOT NULL
			 GROUP BY building_id LIMIT 1`)
		if err != nil {
			log.Warn("import: no free building left to assign", slog.String("user_id", uid.String()))
			break
		}
		if _, err := pg.Exec(`UPDATE meters SET user_id = $1 WHERE building_id = $2 AND user_id IS NULL`, uid, buildingID); err != nil {
			return count, fmt.Errorf("import: assign meters: %w", err)
		}
		count++
	}
	return count, nil
}
