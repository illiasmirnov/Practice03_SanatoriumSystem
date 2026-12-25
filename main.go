package main

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	_ "github.com/go-sql-driver/mysql"
	"html/template"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed templates/*.html
var views embed.FS

type Field struct {
	Name, Label, Kind, RefTable, RefLabel string
	Max                                   int
}
type Entity struct {
	Name, Label string
	Fields      []Field
}

var entities = []Entity{
	{"guests", "Відпочивальники", []Field{{Name: "full_name", Label: "ПІБ", Kind: "text", Max: 100}, {Name: "phone", Label: "Телефон", Kind: "text", Max: 30}}},
	{"rooms", "Номери", []Field{{Name: "room_number", Label: "Номер кімнати", Kind: "text", Max: 20}, {Name: "room_type", Label: "Категорія", Kind: "text", Max: 60}, {Name: "daily_rate", Label: "Ціна за добу, грн", Kind: "number"}}},
	{"procedures", "Процедури", []Field{{Name: "title", Label: "Назва", Kind: "text", Max: 100}, {Name: "price", Label: "Ціна, грн", Kind: "number"}}},
	{"bookings", "Бронювання", []Field{{Name: "guest_id", Label: "Відпочивальник", Kind: "select", RefTable: "guests", RefLabel: "full_name"}, {Name: "room_id", Label: "Номер", Kind: "select", RefTable: "rooms", RefLabel: "room_number"}, {Name: "check_in", Label: "Заїзд", Kind: "date"}, {Name: "check_out", Label: "Виїзд", Kind: "date"}}},
	{"appointments", "Записи на процедури", []Field{{Name: "booking_id", Label: "Бронювання", Kind: "select", RefTable: "bookings", RefLabel: "id"}, {Name: "procedure_id", Label: "Процедура", Kind: "select", RefTable: "procedures", RefLabel: "title"}, {Name: "visit_date", Label: "Дата", Kind: "date"}}},
}

type Option struct {
	ID, Label string
	Selected  bool
}
type Input struct {
	Field
	Value   string
	Options []Option
}
type Row struct {
	ID     string
	Values []string
}
type Metric struct{ Label, Value string }
type Page struct {
	Nav              []Entity
	Entity           Entity
	Rows             []Row
	Inputs           []Input
	ID, Title, Error string
	Metrics          []Metric
	Analysis         []Row
	Mode             string
}
type App struct {
	db   *sql.DB
	tmpl *template.Template
}

func main() {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		dsn = "sanatorium:local-password@tcp(127.0.0.1:3306)/sanatorium?charset=utf8mb4&timeout=5s"
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = db.Ping(); err != nil {
		log.Fatalf("MySQL недоступна: %v. Імпортуйте schema.sql або запустіть docker compose.", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	a := &App{db, template.Must(template.ParseFS(views, "templates/*.html"))}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.dashboard)
	mux.HandleFunc("GET /table/{entity}", a.list)
	mux.HandleFunc("GET /table/{entity}/new", a.form)
	mux.HandleFunc("POST /table/{entity}/new", a.save)
	mux.HandleFunc("GET /table/{entity}/{id}/edit", a.form)
	mux.HandleFunc("POST /table/{entity}/{id}/edit", a.save)
	mux.HandleFunc("POST /table/{entity}/{id}/delete", a.remove)
	server := &http.Server{Addr: "127.0.0.1:8181", Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Println("Відкрийте http://localhost:8181")
	log.Fatal(server.ListenAndServe())
}
func entity(name string) (Entity, bool) {
	for _, e := range entities {
		if e.Name == name {
			return e, true
		}
	}
	return Entity{}, false
}
func cols(e Entity) []string {
	out := []string{}
	for _, f := range e.Fields {
		out = append(out, f.Name)
	}
	return out
}
func scanRows(rows *sql.Rows, n int) ([]Row, error) {
	defer rows.Close()
	result := []Row{}
	for rows.Next() {
		values := make([]string, n+1)
		args := make([]any, n+1)
		for i := range args {
			args[i] = &values[i]
		}
		if err := rows.Scan(args...); err != nil {
			return nil, err
		}
		result = append(result, Row{values[0], values[1:]})
	}
	return result, rows.Err()
}
func (a *App) render(w http.ResponseWriter, p Page) {
	p.Nav = entities
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tmpl.ExecuteTemplate(w, "index.html", p); err != nil {
		log.Println(err)
	}
}
func fail(w http.ResponseWriter, err error) {
	log.Println(err)
	http.Error(w, "Помилка операції з базою даних", 500)
}
func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	p := Page{Mode: "dashboard", Title: "Аналітика санаторію"}
	for _, e := range entities {
		var count int
		if err := a.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM "+e.Name).Scan(&count); err != nil {
			fail(w, err)
			return
		}
		p.Metrics = append(p.Metrics, Metric{e.Label, strconv.Itoa(count)})
	}
	// LEFT JOIN включає процедури, які ще не замовляли.
	rows, err := a.db.QueryContext(r.Context(), "SELECT p.id,p.title,COUNT(a.id),CAST(COUNT(a.id)*p.price AS CHAR) FROM procedures p LEFT JOIN appointments a ON a.procedure_id=p.id GROUP BY p.id,p.title,p.price ORDER BY COUNT(a.id) DESC,p.title")
	if err != nil {
		fail(w, err)
		return
	}
	p.Analysis, err = scanRows(rows, 3)
	if err != nil {
		fail(w, err)
		return
	}
	var revenue string
	err = a.db.QueryRowContext(r.Context(), "SELECT CAST(COALESCE(SUM(DATEDIFF(b.check_out,b.check_in)*r.daily_rate),0) AS CHAR) FROM bookings b JOIN rooms r ON r.id=b.room_id").Scan(&revenue)
	if err != nil {
		fail(w, err)
		return
	}
	p.Metrics = append(p.Metrics, Metric{"Оціночна вартість бронювань, грн", revenue})
	a.render(w, p)
}
func (a *App) list(w http.ResponseWriter, r *http.Request) {
	e, ok := entity(r.PathValue("entity"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	// Імена таблиць/полів лише з фіксованого списку; значення передаються параметрами.
	selections := []string{"t.id"}
	joins := []string{}
	for i, f := range e.Fields {
		if f.RefTable != "" {
			alias := fmt.Sprintf("j%d", i)
			joins = append(joins, " JOIN "+f.RefTable+" "+alias+" ON "+alias+".id=t."+f.Name)
			selections = append(selections, alias+"."+f.RefLabel)
		} else {
			selections = append(selections, "t."+f.Name)
		}
	}
	q := "SELECT " + strings.Join(selections, ",") + " FROM " + e.Name + " t" + strings.Join(joins, "") + " ORDER BY t.id"
	rows, err := a.db.QueryContext(r.Context(), q)
	if err != nil {
		fail(w, err)
		return
	}
	data, err := scanRows(rows, len(e.Fields))
	if err != nil {
		fail(w, err)
		return
	}
	a.render(w, Page{Mode: "list", Title: e.Label, Entity: e, Rows: data})
}
func (a *App) makeForm(r *http.Request, e Entity, id string, values []string) (Page, error) {
	p := Page{Mode: "form", Title: "Додати запис", Entity: e, ID: id}
	if id != "" {
		p.Title = "Редагувати запис"
	}
	for i, f := range e.Fields {
		in := Input{Field: f, Value: values[i]}
		if f.RefTable != "" {
			rows, err := a.db.QueryContext(r.Context(), "SELECT id,"+f.RefLabel+" FROM "+f.RefTable+" ORDER BY id")
			if err != nil {
				return p, err
			}
			list, err := scanRows(rows, 1)
			if err != nil {
				return p, err
			}
			for _, row := range list {
				in.Options = append(in.Options, Option{row.ID, row.Values[0], row.ID == in.Value})
			}
		}
		p.Inputs = append(p.Inputs, in)
	}
	return p, nil
}
func validID(s string) bool { n, err := strconv.Atoi(s); return err == nil && n > 0 }
func (a *App) form(w http.ResponseWriter, r *http.Request) {
	e, ok := entity(r.PathValue("entity"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	values := make([]string, len(e.Fields))
	if id != "" {
		if !validID(id) {
			http.NotFound(w, r)
			return
		}
		args := make([]any, len(values))
		for i := range args {
			args[i] = &values[i]
		}
		err := a.db.QueryRowContext(r.Context(), "SELECT "+strings.Join(cols(e), ",")+" FROM "+e.Name+" WHERE id=?", id).Scan(args...)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
	}
	p, err := a.makeForm(r, e, id, values)
	if err != nil {
		fail(w, err)
		return
	}
	a.render(w, p)
}
func validate(f Field, v string) bool {
	if v == "" {
		return false
	}
	switch f.Kind {
	case "select":
		return validID(v)
	case "date":
		_, err := time.Parse("2006-01-02", v)
		return err == nil
	case "number":
		n, err := strconv.ParseFloat(v, 64)
		return err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 99999999.99
	default:
		return utf8.RuneCountInString(v) <= f.Max
	}
}
func (a *App) save(w http.ResponseWriter, r *http.Request) {
	e, ok := entity(r.PathValue("entity"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	if id != "" && !validID(id) {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Некоректна форма", 400)
		return
	}
	values := make([]string, len(e.Fields))
	message := ""
	for i, f := range e.Fields {
		values[i] = strings.TrimSpace(r.PostForm.Get(f.Name))
		if !validate(f, values[i]) {
			message = "Перевірте поле: " + f.Label
		}
	}
	if e.Name == "bookings" && values[2] >= values[3] {
		message = "Дата виїзду має бути після дати заїзду."
	}
	if message == "" {
		args := make([]any, len(values))
		for i, v := range values {
			args[i] = v
		}
		var q string
		if id == "" {
			q = "INSERT INTO " + e.Name + " (" + strings.Join(cols(e), ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(args)), ",") + ")"
		} else {
			assignments := []string{}
			for _, c := range cols(e) {
				assignments = append(assignments, c+"=?")
			}
			q = "UPDATE " + e.Name + " SET " + strings.Join(assignments, ",") + " WHERE id=?"
			args = append(args, id)
		}
		if _, err := a.db.ExecContext(r.Context(), q, args...); err == nil {
			http.Redirect(w, r, "/table/"+e.Name, http.StatusSeeOther)
			return
		} else {
			log.Println(err)
			message = "Не вдалося зберегти запис. Перевірте унікальність та пов’язані дані."
		}
	}
	p, err := a.makeForm(r, e, id, values)
	if err != nil {
		fail(w, err)
		return
	}
	p.Error = message
	a.render(w, p)
}
func (a *App) remove(w http.ResponseWriter, r *http.Request) {
	e, ok := entity(r.PathValue("entity"))
	id := r.PathValue("id")
	if !ok || !validID(id) {
		http.NotFound(w, r)
		return
	}
	if _, err := a.db.ExecContext(r.Context(), "DELETE FROM "+e.Name+" WHERE id=?", id); err != nil {
		log.Println(err)
		http.Error(w, "Неможливо видалити: спочатку видаліть залежні записи.", 409)
		return
	}
	http.Redirect(w, r, "/table/"+e.Name, http.StatusSeeOther)
}
