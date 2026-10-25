package db

import (
	noteimage "backend/internal/image"
	"backend/internal/user"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func NewDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	return db, nil
}

// AutoMigrate 根据用户模型同步表结构，不插入用户数据。
func AutoMigrate(database *gorm.DB) error {
	return database.AutoMigrate(&user.User{}, &noteimage.Image{})
}
