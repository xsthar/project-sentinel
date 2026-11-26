package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/lib/pq"
)

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func usage() {
	fmt.Println("Usage:")
	fmt.Println("  go run ./cmd/devicekey add <device_id> <name>")
	fmt.Println("  go run ./cmd/devicekey list")
	fmt.Println("  go run ./cmd/devicekey revoke <device_id>")
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://sentinel:sentinel_dev_password@localhost:5432/sentinel?sslmode=disable"
	}

	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		log.Fatalf("could not open the database: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatalf("could not reach the database: %v", err)
	}

	switch os.Args[1] {
	case "add":
		if len(os.Args) < 4 {
			usage()
		}
		addDevice(db, os.Args[2], strings.Join(os.Args[3:], " "))
	case "list":
		listDevices(db)
	case "revoke":
		if len(os.Args) != 3 {
			usage()
		}
		revokeDevice(db, os.Args[2])
	default:
		usage()
	}
}

func addDevice(db *sql.DB, id string, name string) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		log.Fatalf("could not generate a key: %v", err)
	}
	key := "snl_" + hex.EncodeToString(raw)

	_, err := db.Exec(
		"INSERT INTO devices (id, name, key_hash, created_at) VALUES ($1, $2, $3, $4)",
		id, name, hashKey(key), time.Now())
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			log.Fatalf("a device called %q already exists", id)
		}
		log.Fatalf("could not add the device: %v", err)
	}

	fmt.Printf("Device %q added.\n\n", id)
	fmt.Println("Device key (shown only once, copy it now):")
	fmt.Println(key)
}

func listDevices(db *sql.DB) {
	rows, err := db.Query("SELECT id, name, active, created_at, last_seen_at FROM devices ORDER BY id")
	if err != nil {
		log.Fatalf("could not list devices: %v", err)
	}
	defer rows.Close()

	fmt.Printf("%-12s %-30s %-8s %s\n", "DEVICE", "NAME", "ACTIVE", "LAST SEEN")
	for rows.Next() {
		var id, name string
		var active bool
		var created time.Time
		var lastSeen sql.NullTime
		if err := rows.Scan(&id, &name, &active, &created, &lastSeen); err != nil {
			log.Fatalf("could not read a device: %v", err)
		}
		seen := "never"
		if lastSeen.Valid {
			seen = lastSeen.Time.Format("2006-01-02 15:04:05")
		}
		fmt.Printf("%-12s %-30s %-8v %s\n", id, name, active, seen)
	}
	if err := rows.Err(); err != nil {
		log.Fatalf("could not list devices: %v", err)
	}
}

func revokeDevice(db *sql.DB, id string) {
	res, err := db.Exec("UPDATE devices SET active = FALSE WHERE id = $1", id)
	if err != nil {
		log.Fatalf("could not revoke the device: %v", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		log.Fatalf("could not revoke the device: %v", err)
	}
	if n == 0 {
		log.Fatalf("no device called %q", id)
	}
	fmt.Printf("Device %q revoked. Its key no longer works.\n", id)
}
