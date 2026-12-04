BEGIN;
CREATE TABLE books (
    id SERIAL PRIMARY KEY,
    title VARCHAR(150) NOT NULL,
    author VARCHAR(100) NOT NULL,
    year INTEGER NOT NULL CHECK (year BETWEEN 1 AND 9999),
    is_available BOOLEAN NOT NULL DEFAULT TRUE
);
CREATE TABLE readers (
    id SERIAL PRIMARY KEY,
    full_name VARCHAR(100) NOT NULL,
    email VARCHAR(150) NOT NULL UNIQUE
);
CREATE TABLE loans (
    id SERIAL PRIMARY KEY,
    book_id INTEGER NOT NULL REFERENCES books(id),
    reader_id INTEGER NOT NULL REFERENCES readers(id),
    loan_date TIMESTAMP NOT NULL DEFAULT LOCALTIMESTAMP,
    return_date TIMESTAMP NULL
);
CREATE UNIQUE INDEX loans_one_active_per_book ON loans(book_id) WHERE return_date IS NULL;
INSERT INTO books(title,author,year) VALUES
 ('The Go Programming Language','Alan Donovan, Brian Kernighan',2015),
 ('Clean Code','Robert Martin',2008),
 ('Design Patterns','Erich Gamma et al.',1994);
INSERT INTO readers(full_name,email) VALUES
 ('Алиса Ким','alice@example.com'),('Арман Омаров','arman@example.com');
COMMIT;
