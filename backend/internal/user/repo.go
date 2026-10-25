package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrUsernameTaken = errors.New("username already exists")

type UserRepo struct {
	db *gorm.DB
}

func NewUserRepo(db *gorm.DB) *UserRepo {
	return &UserRepo{db: db}
}

// WithTransaction 只把事务连接交给回调，确保查询和更新使用同一事务。
func (ur *UserRepo) WithTransaction(ctx context.Context, fn func(*UserRepo) error) error {
	return ur.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewUserRepo(tx))
	})
}

// FindByUsernameForUpdate 必须在WithTransaction回调中调用。
// username有唯一索引，同一账号的登录和改密会争用同一条记录的锁。
func (ur *UserRepo) FindByUsernameForUpdate(ctx context.Context, username string) (*User, error) {
	var user User
	if err := ur.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (ur *UserRepo) ChangePassword(ctx context.Context, userID int, passwordHash string) error {
	result := ur.db.WithContext(ctx).Model(&User{}).Where("id = ?", userID).Update("password", passwordHash)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("change password: expected one updated user, got %d", result.RowsAffected)
	}
	return nil
}

// Rename 只提交数据库改名；后续Redis失败不会撤销本事务。
func (ur *UserRepo) Rename(ctx context.Context, userID int, newUsername string) error {
	return ur.WithTransaction(ctx, func(txRepo *UserRepo) error {
		var user User
		if err := txRepo.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", userID).First(&user).Error; err != nil {
			return err
		}
		// 原名也视为成功，不能把MySQL的零修改行误判成用户不存在。
		if user.Username == newUsername {
			return nil
		}
		result := txRepo.db.WithContext(ctx).Model(&User{}).
			Where("id = ?", userID).Update("username", newUsername)
		if result.Error != nil {
			var mysqlErr *mysql.MySQLError
			if errors.Is(result.Error, gorm.ErrDuplicatedKey) ||
				(errors.As(result.Error, &mysqlErr) && mysqlErr.Number == 1062) {
				return fmt.Errorf("%w: %w", ErrUsernameTaken, result.Error)
			}
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("rename: expected one updated user, got %d", result.RowsAffected)
		}
		return nil
	})
}

func (ur *UserRepo) CreateUser(user *User, ctx context.Context) error {
	if err := ur.db.WithContext(ctx).Create(user).Error; err != nil {
		// 支持 MySQL 原始重复键错误，以及启用 GORM TranslateError 后的错误。
		var mysqlErr *mysql.MySQLError
		if errors.Is(err, gorm.ErrDuplicatedKey) ||
			(errors.As(err, &mysqlErr) && mysqlErr.Number == 1062) {
			return fmt.Errorf("%w: %w", ErrUsernameTaken, err)
		}
		return err
	}
	return nil
}

func (ur *UserRepo) FindByUsername(username string, ctx context.Context) (*User, error) {
	var user User
	if err := ur.db.WithContext(ctx).Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (ur *UserRepo) FindByID(ctx context.Context, userID int) (*User, error) {
	var user User
	if err := ur.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// UpdateAvatarURL persists only the public URL for the authenticated account.
func (ur *UserRepo) UpdateAvatarURL(ctx context.Context, userID int, avatarURL string) error {
	result := ur.db.WithContext(ctx).Model(&User{}).
		Where("id = ?", userID).
		Update("avatar_url", avatarURL)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// UpdateBio changes only the bio field for the requested user.
func (ur *UserRepo) UpdateBio(ctx context.Context, userID int, bio string) error {
	result := ur.db.WithContext(ctx).Model(&User{}).
		Where("id = ?", userID).
		Update("bio", bio)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 0 {
		return nil
	}

	// MySQL may report zero changed rows when bio already has this value.
	var count int64
	if err := ur.db.WithContext(ctx).Model(&User{}).Where("id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
