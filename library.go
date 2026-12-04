package main

import (
	"database/sql"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

type reader struct {
	ID       int
	FullName string
	Email    string
}

type loan struct {
	ID         int
	BookID     int
	ReaderID   int
	LoanDate   time.Time
	ReturnDate *time.Time
	Title      string
	FullName   string
}

func scanReader(row scanner) (reader, error) {
	var v reader
	err := row.Scan(&v.ID, &v.FullName, &v.Email)
	return v, err
}

func (a app) readers(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(), "SELECT id,full_name,email FROM readers ORDER BY id")
	if err != nil {
		fail(w, err)
		return
	}
	items, err := collect(rows, scanReader)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, items)
}

func (a app) registerReader(w http.ResponseWriter, r *http.Request) {
	var input struct {
		FullName string
		Email    string
	}
	if err := decode(w, r, &input); err != nil {
		fail(w, err)
		return
	}
	if !validText(&input.FullName, 100) || !validText(&input.Email, 150) {
		fail(w, problem{400, "Укажите ФИО и email"})
		return
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email {
		fail(w, problem{400, "Некорректный email"})
		return
	}
	created, err := scanReader(a.db.QueryRowContext(r.Context(), "INSERT INTO readers(full_name,email) VALUES($1,$2) RETURNING id,full_name,email", input.FullName, strings.ToLower(input.Email)))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, created)
}

func (a app) lend(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BookID   int
		ReaderID int
	}
	if err := decode(w, r, &input); err != nil {
		fail(w, err)
		return
	}
	if input.BookID < 1 || input.ReaderID < 1 || input.BookID > 2147483647 || input.ReaderID > 2147483647 {
		fail(w, problem{400, "Нужны положительные BookID и ReaderID"})
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()

	// Все выдачи одного экземпляра проходят через блокировку строки книги.
	var available bool
	var v loan
	v.BookID, v.ReaderID = input.BookID, input.ReaderID
	err = tx.QueryRowContext(ctx, "SELECT title,is_available FROM books WHERE id=$1 FOR UPDATE", v.BookID).Scan(&v.Title, &available)
	if err != nil {
		fail(w, err)
		return
	}
	if !available {
		fail(w, problem{409, "Книга уже выдана"})
		return
	}
	err = tx.QueryRowContext(ctx, "SELECT full_name FROM readers WHERE id=$1", v.ReaderID).Scan(&v.FullName)
	if err != nil {
		fail(w, err)
		return
	}
	err = tx.QueryRowContext(ctx, "INSERT INTO loans(book_id,reader_id) VALUES($1,$2) RETURNING id,loan_date", v.BookID, v.ReaderID).Scan(&v.ID, &v.LoanDate)
	if err == nil {
		_, err = tx.ExecContext(ctx, "UPDATE books SET is_available=false WHERE id=$1", v.BookID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, v)
}

func (a app) returnBook(w http.ResponseWriter, r *http.Request) {
	key, err := id(r)
	if err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()

	// Как и выдача, возврат сначала блокирует книгу.
	var bookID int
	err = tx.QueryRowContext(ctx, "SELECT b.id FROM books b JOIN loans l ON l.book_id=b.id WHERE l.id=$1 FOR UPDATE OF b", key).Scan(&bookID)
	if err != nil {
		fail(w, err)
		return
	}
	var returned time.Time
	err = tx.QueryRowContext(ctx, "UPDATE loans SET return_date=LOCALTIMESTAMP WHERE id=$1 AND return_date IS NULL RETURNING return_date", key).Scan(&returned)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, problem{409, "Эта выдача уже закрыта"})
		return
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, "UPDATE books SET is_available=true WHERE id=$1", bookID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]any{"ID": key, "BookID": bookID, "ReturnDate": returned})
}

func (a app) activeLoans(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.QueryContext(r.Context(), "SELECT l.id,l.book_id,l.reader_id,l.loan_date,b.title,r.full_name FROM loans l JOIN books b ON b.id=l.book_id JOIN readers r ON r.id=l.reader_id WHERE l.return_date IS NULL ORDER BY l.id")
	if err != nil {
		fail(w, err)
		return
	}
	items, err := collect(rows, func(row scanner) (loan, error) {
		var v loan
		err := row.Scan(&v.ID, &v.BookID, &v.ReaderID, &v.LoanDate, &v.Title, &v.FullName)
		return v, err
	})
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, items)
}

func (a app) statistics(w http.ResponseWriter, r *http.Request) {
	var total, available, readers, active int
	err := a.db.QueryRowContext(r.Context(), "SELECT COUNT(*),COUNT(*) FILTER (WHERE is_available),(SELECT COUNT(*) FROM readers),(SELECT COUNT(*) FROM loans WHERE return_date IS NULL) FROM books").Scan(&total, &available, &readers, &active)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]int{"totalBooks": total, "availableBooks": available, "registeredReaders": readers, "activeLoans": active})
}
