package auth

// RegisterRequest is the body for POST /auth/register. AccountType selects the
// data-scope axis at sign-up: individual (daire), business (işletme) or site
// (site yönetimi). Enterprise is provisioned manually (custom), not self-serve.
type RegisterRequest struct {
	Email       string `json:"email" example:"ahmet@example.com"`
	Password    string `json:"password" example:"Sifre123"`
	FullName    string `json:"full_name" example:"Ahmet Yılmaz"`
	Phone       string `json:"phone,omitempty" example:"5551112233"`
	AccountType string `json:"account_type,omitempty" example:"individual"`
}

// LoginRequest is the body for POST /auth/login.
type LoginRequest struct {
	Email    string `json:"email" example:"ahmet@example.com"`
	Password string `json:"password" example:"Sifre123"`
}

// TOTPVerifyRequest carries a 6-digit TOTP code.
type TOTPVerifyRequest struct {
	Code string `json:"code" example:"123456"`
}

// ChangePasswordRequest is the body for POST /auth/change-password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// RefreshRequest carries an opaque refresh token.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// TokenResponse is returned after a successful authentication.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// TOTPSetupResponse carries the provisioning data for an authenticator app.
type TOTPSetupResponse struct {
	Secret string `json:"secret"`
	URL    string `json:"url"`
}

// TOTPChallengeResponse is returned by login when MFA is required.
type TOTPChallengeResponse struct {
	TOTPRequired bool   `json:"totp_required"`
	PartialToken string `json:"partial_token"`
	Message      string `json:"message"`
}
