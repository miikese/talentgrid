// Admin provisioning is a server-side command, never a public registration route.
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/miikese/talentgrid/internal/config"
	"github.com/miikese/talentgrid/internal/db"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
	"io"
	"log"
	"os"
	"strings"
)

func main() {
	email := flag.String("email", "", "administrator email")
	name := flag.String("name", "Administrator", "display name")
	flag.Parse()
	if !strings.Contains(*email, "@") || len(*email) > 254 || len(strings.TrimSpace(*name)) < 2 {
		log.Fatal("provide a valid -email and -name")
	}
	fmt.Fprint(os.Stderr, "Administrator password: ")
	var password []byte
	var err error
	if term.IsTerminal(int(os.Stdin.Fd())) {
		password, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	} else {
		password, err = io.ReadAll(io.LimitReader(os.Stdin, 256))
		password = []byte(strings.TrimRight(string(password), "\r\n"))
	}
	if err != nil || len(password) < 8 || len(password) > 72 {
		log.Fatal("password must be 8–72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	for i := range password {
		password[i] = 0
	}
	if err != nil {
		log.Fatal("could not hash password")
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	pool, err := db.New(cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if cfg.AutoMigrate {
		if err := db.Migrate(context.Background(), pool, "migrations"); err != nil {
			log.Fatal(err)
		}
	}
	var id string
	err = pool.QueryRow(context.Background(), `INSERT INTO users(email,full_name,password_hash,role) VALUES($1,$2,$3,'admin') ON CONFLICT (LOWER(email)) DO UPDATE SET full_name=excluded.full_name,password_hash=excluded.password_hash,role='admin',is_active=true,is_suspended=false,token_version=users.token_version+1 RETURNING id::text`, strings.ToLower(strings.TrimSpace(*email)), strings.TrimSpace(*name), string(hash)).Scan(&id)
	if err != nil {
		log.Fatal("could not provision administrator: ", err)
	}
	fmt.Println("Administrator ready. Sign in through the normal login form.")
}
