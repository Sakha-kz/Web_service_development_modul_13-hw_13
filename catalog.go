package main

import (
	"net/http"
	"strconv"
)

type Book struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Year        int    `json:"year"`
	IsAvailable bool   `json:"isAvailable"`
}

const columns = "id, title, author, year, is_available"

func scanItem(row scanner) (Book, error) {
	var item Book
	err := row.Scan(&item.ID, &item.Title, &item.Author, &item.Year, &item.IsAvailable)
	return item, err
}

func (a app) list(w http.ResponseWriter, r *http.Request) {
	query := "SELECT " + columns + " FROM books"
	var args []any

	rows, err := a.db.QueryContext(r.Context(), query+" ORDER BY id", args...)
	if err != nil {
		fail(w, err)
		return
	}
	items, err := collect(rows, scanItem)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, items)
}

func (a app) get(w http.ResponseWriter, r *http.Request) {
	key, err := id(r)
	if err != nil {
		fail(w, err)
		return
	}
	item, err := scanItem(a.db.QueryRowContext(r.Context(), "SELECT "+columns+" FROM books WHERE id=$1", key))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, item)
}

func (a app) create(w http.ResponseWriter, r *http.Request) {
	var item Book
	if err := decode(w, r, &item); err != nil {
		fail(w, err)
		return
	}
	if !(validText(&item.Title, 150) && validText(&item.Author, 100) && item.Year >= 1 && item.Year <= 9999) {
		fail(w, problem{400, "Проверьте обязательные поля и числовые ограничения"})
		return
	}
	created, err := scanItem(a.db.QueryRowContext(r.Context(), "INSERT INTO books (title,author,year) VALUES ($1,$2,$3) RETURNING "+columns, item.Title, item.Author, item.Year))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", "/books/"+strconv.Itoa(created.ID))
	reply(w, 201, created)
}

func (a app) update(w http.ResponseWriter, r *http.Request) {
	key, err := id(r)
	if err != nil {
		fail(w, err)
		return
	}
	var item Book
	if err := decode(w, r, &item); err != nil {
		fail(w, err)
		return
	}
	if !(validText(&item.Title, 150) && validText(&item.Author, 100) && item.Year >= 1 && item.Year <= 9999) {
		fail(w, problem{400, "Укажите название, автора и год от 1 до 9999"})
		return
	}
	saved, err := scanItem(a.db.QueryRowContext(r.Context(), "UPDATE books SET title=$1,author=$2,year=$3 WHERE id=$4 RETURNING "+columns, item.Title, item.Author, item.Year, key))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, saved)
}

func (a app) delete(w http.ResponseWriter, r *http.Request) {
	key, err := id(r)
	if err == nil {
		err = a.remove(r.Context(), "DELETE FROM books WHERE id=$1", key)
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 204, nil)
}
