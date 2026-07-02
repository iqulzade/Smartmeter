@echo off
REM ============================================================
REM  SmartMeter - local dev runner (NO Docker)
REM  Starts BOTH apps in their own windows:
REM    - Backend  (Go + Fiber)   -> http://localhost:8080
REM    - Frontend (Next.js)      -> http://localhost:3000
REM
REM  Requirements:
REM    - Go and Node.js installed
REM    - A reachable PostgreSQL/TimescaleDB (set DATABASE_URL below or in
REM      backend/.env). Redis is optional (backend runs without it).
REM
REM  Note: godotenv does NOT override variables already set here, so backend/.env
REM  fills in anything left unset (e.g. IYZICO_* keys for real payments).
REM ============================================================
setlocal

REM ---- Backend runtime config (these win over backend/.env) ----
set "ENVIRONMENT=dev"
set "LOG_LEVEL=debug"
set "SERVER_PORT=8080"
if "%DATABASE_URL%"=="" set "DATABASE_URL=postgres://postgres:postgres@localhost:5432/smartmeter_db?sslmode=disable"
if "%REDIS_URL%"=="" set "REDIS_URL=redis://localhost:6379"
if "%JWT_SECRET%"=="" set "JWT_SECRET=local-dev-secret-change-me-please"
set "TOTP_ISSUER=SmartMeter"

echo Starting backend API  -^> http://localhost:8080  (Swagger: /swagger/index.html)
start "SmartMeter API" cmd /k "cd /d "%~dp0backend" && go run ./cmd/api"

echo Starting frontend web -^> http://localhost:3000
start "SmartMeter Web" cmd /k "cd /d "%~dp0frontend" && (if not exist node_modules npm install) && npm run dev"

echo.
echo Two windows opened. Close them (or Ctrl+C inside) to stop each app.
echo Backend needs PostgreSQL reachable at DATABASE_URL.
endlocal
