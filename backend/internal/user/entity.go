package user

type User struct {
	ID        int    `gorm:"primaryKey" json:"id"`
	Username  string `gorm:"unique" json:"username"`
	Password  string `json:"-"`
	AvatarURL string `gorm:"column:avatar_url" json:"avatar_url"`
	Bio       string `gorm:"column:bio" json:"bio"`
}

type CreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type RefreshResponse struct {
	AccessToken string `json:"access_token"`
}

type FindByIDRequest struct {
	ID int `json:"id"`
}

type FindByIDResponse struct {
	Username string `json:"username"`
}

type GetProfileRequest struct {
	ID int `json:"id"`
}

type GetProfileResponse struct {
	ID        int    `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
	Bio       string `json:"bio"`
}

type FindByUsernameRequest struct {
	Username string `json:"username"`
}

type FindByUsernameResponse struct {
	ID int `json:"id"`
}

type ChangePasswordRequest struct {
	Username           string `json:"username"`
	OldPassword        string `json:"old_password"`
	NewPassword        string `json:"new_password"`
	ConfirmNewPassword string `json:"confirm_new_password"`
}

type RenameRequest struct {
	NewUsername string `json:"new_username"`
}

type RenameResponse struct {
	AccessToken string `json:"access_token"`
}

type AvatarResponse struct {
	AvatarURL string `json:"avatar_url"`
}

type UpdateProfileRequest struct {
	Bio string `json:"bio"`
}

type UpdateProfileResponse struct {
	Message string `json:"message"`
}
