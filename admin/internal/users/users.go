package users

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID         int
	Login      string
	Name       string
	Password   string // hash
	Active     bool
	CreateUID  *int
	CreateDate time.Time
	WriteUID   *int
	WriteDate  time.Time
}

type Repository struct {
	Pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{Pool: pool}
}

func (r *Repository) List(ctx context.Context) ([]User, error) {
	rows, err := r.Pool.Query(ctx, `
		SELECT id, login, COALESCE(name,''), password_hash, active,
		       create_uid, create_date, write_uid, write_date
		FROM res_users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Login, &u.Name, &u.Password, &u.Active,
			&u.CreateUID, &u.CreateDate, &u.WriteUID, &u.WriteDate); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *Repository) GetByLogin(ctx context.Context, login string) (*User, error) {
	row := r.Pool.QueryRow(ctx, `
		SELECT id, login, COALESCE(name,''), password_hash, active,
		       create_uid, create_date, write_uid, write_date
		FROM res_users WHERE login=$1`, login)
	var u User
	if err := row.Scan(&u.ID, &u.Login, &u.Name, &u.Password, &u.Active,
		&u.CreateUID, &u.CreateDate, &u.WriteUID, &u.WriteDate); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) Create(ctx context.Context, login, name, password string, uid int) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = r.Pool.Exec(ctx, `
		INSERT INTO res_users (login, name, password_hash, active, create_uid, create_date, write_uid, write_date)
		VALUES ($1,$2,$3,true,$4,NOW(),$4,NOW())`, login, name, string(hash), uid)
	return err
}

func (r *Repository) SetPassword(ctx context.Context, id int, password string, uid int) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = r.Pool.Exec(ctx, `
		UPDATE res_users SET password_hash=$1, write_uid=$2, write_date=NOW() WHERE id=$3`,
		string(hash), uid, id)
	return err
}

func (r *Repository) SetActive(ctx context.Context, id int, active bool, uid int) error {
	_, err := r.Pool.Exec(ctx, `
		UPDATE res_users SET active=$1, write_uid=$2, write_date=NOW() WHERE id=$3`,
		active, uid, id)
	return err
}

func (r *Repository) CheckPassword(u *User, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)) == nil
}
