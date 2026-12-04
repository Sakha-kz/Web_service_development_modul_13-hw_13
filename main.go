package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed web.html
var page []byte

type app struct{ db *sql.DB }
type problem struct {
	status  int
	message string
}

func (p problem) Error() string { return p.message }

func reply(w http.ResponseWriter, status int, value any) {
	if status != 204 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.WriteHeader(status)
	if status != 204 {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func fail(w http.ResponseWriter, err error) {
	var p problem
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &p):
		reply(w, p.status, map[string]string{"error": p.message})
	case errors.Is(err, sql.ErrNoRows):
		reply(w, 404, map[string]string{"error": "Запись не найдена"})
	case errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23503"):
		reply(w, 409, map[string]string{"error": "Операция конфликтует с существующей записью или связью"})
	default:
		log.Printf("Запрос не выполнен: %T", err)
		reply(w, 500, map[string]string{"error": "Ошибка при обращении к базе данных"})
	}
}

func decode(w http.ResponseWriter, r *http.Request, target any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || d.Decode(new(any)) != io.EOF {
		return problem{400, "Ожидается один корректный JSON-объект"}
	}
	return nil
}

func id(r *http.Request) (int, error) {
	n, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || n < 1 || n > 2147483647 {
		return 0, problem{400, "ID должен быть положительным целым числом PostgreSQL"}
	}
	return n, nil
}

func validText(s *string, max int) bool {
	*s = strings.TrimSpace(*s)
	return *s != "" && !strings.ContainsRune(*s, 0) && utf8.RuneCountInString(*s) <= max
}

type scanner interface{ Scan(...any) error }

func collect[T any](rows *sql.Rows, scan func(scanner) (T, error)) ([]T, error) {
	defer rows.Close()
	items := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a app) remove(ctx context.Context, query string, key int) error {
	result, err := a.db.ExecContext(ctx, query, key)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (a app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ui", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /ui", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /books", a.list)
	mux.HandleFunc("GET /books/{id}", a.get)
	mux.HandleFunc("POST /books", a.create)
	mux.HandleFunc("PUT /books/{id}", a.update)
	mux.HandleFunc("DELETE /books/{id}", a.delete)
	mux.HandleFunc("GET /readers", a.readers)
	mux.HandleFunc("POST /readers", a.registerReader)
	mux.HandleFunc("POST /loans", a.lend)
	mux.HandleFunc("PUT /loans/{id}/return", a.returnBook)
	mux.HandleFunc("GET /loans/active", a.activeLoans)
	mux.HandleFunc("GET /statistics", a.statistics)
	return mux
}

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("Укажите DATABASE_URL. См. README.md")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal("Некорректная конфигурация PostgreSQL")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = db.PingContext(ctx)
	cancel()
	if err != nil {
		log.Fatalf("PostgreSQL недоступен. Проверьте адрес, базу и учётные данные (%T)", err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8083"
	}
	addr := fmt.Sprintf("127.0.0.1:%s", port)
	server := http.Server{Addr: addr, Handler: app{db}.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second}
	log.Printf("PostgreSQL подключён. Интерфейс: http://%s/ui", addr)
	log.Fatal(server.ListenAndServe())
}
