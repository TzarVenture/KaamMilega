// Command load_locations puts the client's 13 markets and their areas (list of 16 Dec 2026) in the
// database and makes them the only active cities. Other cities are switched off, never deleted.
//
// It is a dry run unless -confirm is passed, and -confirm needs a file for the backup of the
// cities as they are now:
//
//	go run ./cmd/load_locations -env .env
//	go run ./cmd/load_locations -env .env -confirm -backup cities-before.json
//
// Running it again adds nothing twice and keeps what admins have changed on areas. It does set the 13
// cities back to this list (name, state, cluster, coverage, switched on) and switches off any city an
// admin has added later, so run it only to load this list.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"km-backend/internal/features/city"

	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	envFile := flag.String("env", ".env", "file with MONGO_URI and DB_NAME")
	confirm := flag.Bool("confirm", false, "write the changes (default is a dry run)")
	backup := flag.String("backup", "", "new file for the backup of the cities, needed with -confirm")
	flag.Parse()
	if *confirm && *backup == "" {
		log.Fatal("-confirm needs -backup <new file>")
	}

	_ = godotenv.Load(*envFile)
	uri, dbName := os.Getenv("MONGO_URI"), os.Getenv("DB_NAME")
	if uri == "" {
		log.Fatal("MONGO_URI not set in the environment or the -env file")
	}
	if dbName == "" {
		dbName = "km-backend" // the server's default (internal/config)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		log.Fatalf("connecting: %v", err)
	}
	defer client.Disconnect(ctx)
	db := client.Database(dbName)
	if n, err := db.Collection("cities").CountDocuments(ctx, bson.M{}); err != nil {
		log.Fatalf("reading cities: %v", err)
	} else if n == 0 {
		log.Fatalf("database %q has no cities: check DB_NAME", dbName)
	}

	if *confirm {
		// O_EXCL: never write over an earlier backup
		f, err := os.OpenFile(*backup, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			log.Fatalf("backup file: %v", err)
		}
		n, err := city.BackupCities(ctx, db, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			log.Fatalf("backup: %v (nothing was changed)", err)
		}
		fmt.Printf("Backed up %d cities to %s\n", n, *backup)
	}

	r, err := city.LoadClientLocations(ctx, db, *confirm)
	if r != nil {
		if *confirm {
			fmt.Println("Done:")
		} else {
			fmt.Println("Dry run, nothing changed. It would:")
		}
		fmt.Printf("  add %d cities: %s\n", len(r.Added), strings.Join(r.Added, ", "))
		fmt.Printf("  keep %d cities: %s\n", len(r.Reused), strings.Join(r.Reused, ", "))
		fmt.Printf("  switch off %d cities: %s\n", len(r.TurnedOff), strings.Join(r.TurnedOff, ", "))
		fmt.Printf("  add %d areas\n", r.AreasAdded)
	}
	if err != nil {
		log.Fatalf("stopped: %v", err)
	}
}
