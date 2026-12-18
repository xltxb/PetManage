// Command platform-admin creates a platform console account, or resets its
// password if it exists. The password is read from PLATFORM_ADMIN_PASSWORD
// or, if that is unset, from standard input.
//
//	DB_DSN=... go run ./cmd/platform-admin -username ops
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func main() {
	username := flag.String("username", "", "platform admin username")
	flag.Parse()
	if strings.TrimSpace(*username) == "" {
		log.Fatal("-username is required")
	}
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("DB_DSN is required")
	}
	password := os.Getenv("PLATFORM_ADMIN_PASSWORD")
	if password == "" {
		fmt.Fprint(os.Stderr, "password: ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		password = strings.TrimRight(line, "\r\n")
	}
	if utf8.RuneCountInString(password) < 12 {
		log.Fatal("the password must have at least 12 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		log.Fatal(err)
	}
	err = db.Exec(`INSERT INTO platform_admins (username, password_hash) VALUES (?, ?)
		ON CONFLICT (username) DO UPDATE SET password_hash = EXCLUDED.password_hash, status = 1`,
		strings.TrimSpace(*username), string(hash)).Error
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("platform admin %q saved\n", strings.TrimSpace(*username))
}
