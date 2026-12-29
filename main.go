package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"time"

	_ "github.com/lib/pq"
)

var priceColumns = []string{"id", "name", "category", "price", "create_date"}

type importStats struct {
	TotalItems      int64       `json:"total_items"`
	TotalCategories int64       `json:"total_categories"`
	TotalPrice      json.Number `json:"total_price"`
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(envOr("POSTGRES_USER", "validator"), envOr("POSTGRES_PASSWORD", "val1dat0r")),
		Host:     net.JoinHostPort(envOr("POSTGRES_HOST", "localhost"), envOr("POSTGRES_PORT", "5432")),
		Path:     "/" + envOr("POSTGRES_DB", "project-sem-1"),
		RawQuery: "sslmode=disable",
	}
	db, err := sql.Open("postgres", dsn.String())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		log.Fatal("connect to PostgreSQL: ", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v0/prices", uploadPrices(db))
	mux.HandleFunc("GET /api/v0/prices", downloadPrices(db))
	server := &http.Server{Addr: "127.0.0.1:8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Print("listening on ", server.Addr)
	log.Fatal(server.Serve(listener))
}

func downloadPrices(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var archive bytes.Buffer
		if err := writePricesZIP(db, r, &archive); err != nil {
			log.Printf("export prices: %v", err)
			http.Error(w, "could not export prices", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="prices.zip"`)
		if _, err := archive.WriteTo(w); err != nil {
			log.Printf("send prices archive: %v", err)
		}
	}
}

func writePricesZIP(db *sql.DB, r *http.Request, dst io.Writer) error {
	rows, err := db.QueryContext(r.Context(), `
		SELECT id, name, category, price, to_char(create_date, 'YYYY-MM-DD')
		FROM prices`)
	if err != nil {
		return err
	}
	defer rows.Close()

	archive := zip.NewWriter(dst)
	entry, err := archive.Create("data.csv")
	if err != nil {
		return err
	}

	output := csv.NewWriter(entry)
	if err := output.Write(priceColumns); err != nil {
		return err
	}
	var row [5]string
	for rows.Next() {
		if err := rows.Scan(&row[0], &row[1], &row[2], &row[3], &row[4]); err != nil {
			return err
		}
		if err := output.Write(row[:]); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	output.Flush()
	if err := output.Error(); err != nil {
		return err
	}
	return archive.Close()
}

func uploadPrices(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const maxUpload = 32 << 20
		r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
		file, header, err := r.FormFile("file")
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "upload is too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "expected a ZIP in multipart field file", http.StatusBadRequest)
			}
			return
		}
		defer file.Close()

		archive, err := zip.NewReader(file, header.Size)
		if err != nil {
			http.Error(w, "invalid ZIP archive", http.StatusBadRequest)
			return
		}

		var input io.ReadCloser
		for _, entry := range archive.File {
			if !entry.FileInfo().IsDir() && path.Ext(entry.Name) == ".csv" {
				input, err = entry.Open()
				break
			}
		}
		if err != nil || input == nil {
			http.Error(w, "ZIP must contain a readable CSV file", http.StatusBadRequest)
			return
		}
		defer input.Close()
		csvRows := csv.NewReader(input)
		columns, err := csvRows.Read()
		if err != nil || !slices.Equal(columns, priceColumns) {
			http.Error(w, "invalid CSV header", http.StatusBadRequest)
			return
		}

		ctx := r.Context()
		databaseError := func(err error) {
			log.Printf("import prices: %v", err)
			http.Error(w, "could not save prices", http.StatusInternalServerError)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			databaseError(err)
			return
		}
		defer tx.Rollback()

		stmt, err := tx.PrepareContext(ctx, `INSERT INTO prices (id, name, category, price, create_date) VALUES ($1, $2, $3, $4, $5)`)
		if err != nil {
			databaseError(err)
			return
		}
		defer stmt.Close()

		var stats importStats
		for {
			row, err := csvRows.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				http.Error(w, "invalid CSV data", http.StatusBadRequest)
				return
			}
			if _, err := stmt.ExecContext(ctx, row[0], row[1], row[2], row[3], row[4]); err != nil {
				databaseError(err)
				return
			}
			stats.TotalItems++
		}
		var totalPrice string
		err = tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT category), COALESCE(SUM(price), 0)::text FROM prices`).
			Scan(&stats.TotalCategories, &totalPrice)
		if err != nil {
			databaseError(err)
			return
		}
		stats.TotalPrice = json.Number(totalPrice)
		if err := tx.Commit(); err != nil {
			databaseError(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(stats); err != nil {
			log.Printf("send import statistics: %v", err)
		}
	}
}
