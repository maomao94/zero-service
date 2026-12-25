package gormmodel

import (
	"context"
	"database/sql"
	"time"

	"zero-service/common/gormx"
)

// OpenAppSecret 开放平台应用密钥：按版本保留多条记录，Basic 密码保存摘要，签名密钥加密保存。
// 当前生效记录 expire_at 为 NULL；重置后的旧密钥保留 24h，到期后标记 status=3（已失效）。
type OpenAppSecret struct {
	gormx.StringIDModel
	gormx.TimeMixin
	AppId         string       `gorm:"column:app_id;type:varchar(40);index:idx_open_app_secret_app_status;comment:应用ID"`
	SecretHash    string       `gorm:"column:secret_hash;type:char(64);comment:sha256(secret)"`
	SignKeyCipher string       `gorm:"column:sign_key_cipher;type:text;comment:加密后的HMAC签名密钥"`
	Status        int          `gorm:"column:status;default:1;index:idx_open_app_secret_app_status;comment:状态 1-生效 2-待失效 3-已失效"`
	ExpireAt      sql.NullTime `gorm:"column:expire_at;comment:失效时间"`
}

func (OpenAppSecret) TableName() string { return "open_app_secret" }

type OpenAppSecretStore struct {
	db *gormx.DB
}

func NewOpenAppSecretStore(db *gormx.DB) *OpenAppSecretStore {
	return &OpenAppSecretStore{db: db}
}

func (s *OpenAppSecretStore) Create(ctx context.Context, secret *OpenAppSecret) error {
	return s.db.WithContext(ctx).Create(secret).Error
}

// ListUsable 返回当前可用于鉴权的密钥：
// status=1 生效中，status=2 且尚未到 expire_at（重置后的旧密钥保留窗口）。
// 同一应用若因并发出现多条 status=1，由调用方按 id 倒序只取最新一条。
func (s *OpenAppSecretStore) ListUsable(ctx context.Context, now time.Time) ([]OpenAppSecret, error) {
	var secrets []OpenAppSecret
	err := s.db.WithContext(ctx).
		Where("status = ? OR (status = ? AND expire_at > ?)", 1, 2, now).
		Order("app_id ASC, id DESC").
		Find(&secrets).Error
	if err != nil {
		return nil, err
	}
	return secrets, nil
}

// FindActiveByAppId 返回应用当前生效的密钥记录（status=1），多条时取最新一条。
func (s *OpenAppSecretStore) FindActiveByAppId(ctx context.Context, appID string) (*OpenAppSecret, error) {
	var secret OpenAppSecret
	err := s.db.WithContext(ctx).
		Where("app_id = ? AND status = ?", appID, 1).
		Order("id DESC").
		First(&secret).Error
	if err != nil {
		return nil, err
	}
	return &secret, nil
}

// Replace 将应用当前生效的 Basic 密钥和签名密钥标记为 24 小时后失效，并写入新凭据。
// 只更新 status=1 的当前记录，已处于待失效状态的旧记录保留各自原有失效时间。
func (s *OpenAppSecretStore) Replace(ctx context.Context, appID, newHash, signKeyCipher string, expireAt time.Time) error {
	return s.db.WithContext(ctx).Transact(func(tx *gormx.DB) error {
		if err := tx.Model(&OpenAppSecret{}).
			Where("app_id = ? AND status = ?", appID, 1).
			Updates(map[string]any{"status": 2, "expire_at": expireAt}).Error; err != nil {
			return err
		}
		return tx.Create(&OpenAppSecret{
			AppId:         appID,
			SecretHash:    newHash,
			SignKeyCipher: signKeyCipher,
			Status:        1,
		}).Error
	})
}

// MarkExpired 将超过保留期仍处于待失效状态的旧密钥标记为已失效（status=3）。
func (s *OpenAppSecretStore) MarkExpired(ctx context.Context, now time.Time) (int64, error) {
	result := s.db.WithContext(ctx).Model(&OpenAppSecret{}).
		Where("status = ? AND expire_at IS NOT NULL AND expire_at <= ?", 2, now).
		Update("status", 3)
	return result.RowsAffected, result.Error
}

// UpdateSignKey 更新当前生效记录的签名密钥密文。
func (s *OpenAppSecretStore) UpdateSignKey(ctx context.Context, appID, signKeyCipher string) error {
	return s.db.WithContext(ctx).Model(&OpenAppSecret{}).
		Where("app_id = ? AND status = ?", appID, 1).
		Update("sign_key_cipher", signKeyCipher).Error
}
