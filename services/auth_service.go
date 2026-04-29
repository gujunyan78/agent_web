package services

import (
	"errors"

	"agent_web/models"

	"github.com/dchest/captcha"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AuthService 认证服务：登录、验证码、密码管理
type AuthService struct {
	DB *gorm.DB
}

// GenerateCaptcha 生成验证码，返回验证码 ID
func (s *AuthService) GenerateCaptcha() string {
	return captcha.New()
}

// VerifyCaptcha 校验验证码
func (s *AuthService) VerifyCaptcha(captchaID, answer string) bool {
	return captcha.VerifyString(captchaID, answer)
}

// Login 登录逻辑：先校验验证码→再校验用户名密码→检查账户状态
func (s *AuthService) Login(username, password, captchaID, captchaAnswer string) (*models.AgentUser, error) {
	// 1. 校验验证码
	if !s.VerifyCaptcha(captchaID, captchaAnswer) {
		return nil, errors.New("验证码错误")
	}

	// 2. 查询用户
	var user models.AgentUser
	if err := s.DB.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("用户名或密码错误")
		}
		return nil, err
	}

	// 3. 校验密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("用户名或密码错误")
	}

	// 4. 检查账户状态
	if user.Status == 0 {
		return nil, errors.New("账户已被禁用")
	}

	return &user, nil
}

// ChangePassword 修改密码：验证旧密码→哈希新密码→更新数据库
func (s *AuthService) ChangePassword(userID uint, oldPassword, newPassword string) error {
	var user models.AgentUser
	if err := s.DB.First(&user, userID).Error; err != nil {
		return err
	}

	// 校验旧密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("当前密码错误")
	}

	// 哈希新密码
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	// 更新密码和 must_change_pwd 标志
	return s.DB.Model(&user).Updates(map[string]any{
		"password_hash":   string(hash),
		"must_change_pwd": 0,
	}).Error
}

// ResetPassword 重置用户密码（管理员操作，无需验证旧密码）
func (s *AuthService) ResetPassword(userID uint, newPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.DB.Model(&models.AgentUser{}).Where("id = ?", userID).Updates(map[string]any{
		"password_hash":   string(hash),
		"must_change_pwd": 1,
	}).Error
}

// EnsureDefaultAdmin 检查并创建默认 admin 账户（密码 88888888）
func (s *AuthService) EnsureDefaultAdmin() error {
	var count int64
	s.DB.Model(&models.AgentUser{}).Where("username = ?", "admin").Count(&count)
	if count > 0 {
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("88888888"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	admin := models.AgentUser{
		Username:      "admin",
		PasswordHash:  string(hash),
		Role:          "platform_admin",
		Status:        1,
		MustChangePwd: 1,
	}
	return s.DB.Create(&admin).Error
}
