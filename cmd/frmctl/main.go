package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"family-resource-management/internal/domain/access"
	"family-resource-management/internal/infrastructure/persistence/sqlite"
	"family-resource-management/pkg/apitoken"
	"family-resource-management/pkg/idgen"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "frmctl:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return errors.New("a command is required")
	}

	switch args[0] {
	case "bootstrap":
		return runBootstrap(args[1:])
	case "token":
		return runToken(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runBootstrap(args []string) error {
	fs := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	familyName := fs.String("family", "", "family name")
	userName := fs.String("user", "", "user name")
	claimLegacy := fs.Bool("claim-legacy", false, "assign legacy items to the new family")
	if err := fs.Parse(args); err != nil {
		return err
	}

	familyValue := strings.TrimSpace(*familyName)
	userValue := strings.TrimSpace(*userName)
	if familyValue == "" || userValue == "" {
		return errors.New("bootstrap requires --family and --user")
	}

	ctx := context.Background()
	db, err := sqlite.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	repo := sqlite.NewAuthRepository(db)
	now := time.Now().UTC()
	family := access.Family{ID: idgen.New(), Name: familyValue, CreatedAt: now}
	user := access.User{ID: idgen.New(), FamilyID: family.ID, Name: userValue, CreatedAt: now}

	plain, hash, prefix, err := apitoken.Generate()
	if err != nil {
		return err
	}
	token := access.Token{
		ID:          idgen.New(),
		FamilyID:    family.ID,
		UserID:      user.ID,
		TokenHash:   hash,
		TokenPrefix: prefix,
		CreatedAt:   now,
	}

	if err := repo.CreateFamily(ctx, family); err != nil {
		return err
	}
	if err := repo.CreateUser(ctx, user); err != nil {
		return err
	}
	if err := repo.CreateToken(ctx, token); err != nil {
		return err
	}

	claimed := int64(0)
	if *claimLegacy {
		claimed, err = repo.ClaimLegacyItems(ctx, family.ID)
		if err != nil {
			return err
		}
	}

	fmt.Printf("Family ID: %s\n", family.ID)
	fmt.Printf("User ID:   %s\n", user.ID)
	fmt.Printf("Token ID:  %s\n", token.ID)
	if *claimLegacy {
		fmt.Printf("Legacy items claimed: %d\n", claimed)
	}
	fmt.Printf("Token:     %s\n", plain)
	fmt.Println("Store this token securely; it is shown only once.")
	return nil
}

func runToken(args []string) error {
	if len(args) == 0 || args[0] != "revoke" {
		return errors.New("usage: frmctl token revoke --id <token-id> [--db <path>]")
	}

	fs := flag.NewFlagSet("token revoke", flag.ContinueOnError)
	dbPath := fs.String("db", defaultDBPath(), "SQLite database path")
	tokenID := fs.String("id", "", "token id")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if strings.TrimSpace(*tokenID) == "" {
		return errors.New("token revoke requires --id")
	}

	ctx := context.Background()
	db, err := sqlite.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if err := sqlite.NewAuthRepository(db).RevokeToken(ctx, *tokenID); err != nil {
		return err
	}
	fmt.Printf("Revoked token: %s\n", *tokenID)
	return nil
}

func defaultDBPath() string {
	if value := strings.TrimSpace(os.Getenv("SQLITE_PATH")); value != "" {
		return value
	}
	return "./data/family.db"
}

func printUsage() {
	fmt.Println(`frmctl manages families, users and API tokens.

Usage:
  frmctl bootstrap --family <name> --user <name> [--claim-legacy] [--db <path>]
  frmctl token revoke --id <token-id> [--db <path>]

Environment:
  SQLITE_PATH   default database path when --db is omitted`)
}
