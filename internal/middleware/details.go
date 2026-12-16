package middleware

import (
	"einvoice-access-point/internal/data/database"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func GetUserDetails(c *fiber.Ctx) (*UserDataClaims, error) {
	claims, ok := c.Locals("userClaims").(*UserDataClaims)
	if !ok || claims == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "user claims not found")
	}

	if claims.ID == "" {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid user data in token")
	}

	return claims, nil
}

func GetAdminDetails(c *fiber.Ctx) (*AdminDataClaims, error) {
	claims, ok := c.Locals("adminClaims").(*AdminDataClaims)
	if !ok || claims == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "admin claims not found")
	}

	if claims.ID == "" || claims.Email == "" {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "invalid admin data in token")
	}

	return claims, nil
}

func GetDatabaseInstance(IsSandbox bool, prodDB, sandboxDB *database.Database) *gorm.DB {
	if IsSandbox {
		return sandboxDB.Postgresql.DB()
	}
	return prodDB.Postgresql.DB()
}
