Create the secret files used by the docker-compose examples (never commit them):

```bash
openssl rand -base64 24 > examples/secrets/admin_password
openssl rand -hex 16    > examples/secrets/db_password
# PostgreSQL:
echo "postgres://plenum:$(cat examples/secrets/db_password)@db:5432/plenum?sslmode=disable" > examples/secrets/db_dsn
# MariaDB (use this instead for docker-compose.mariadb.yml):
echo "plenum:$(cat examples/secrets/db_password)@tcp(db:3306)/plenum" > examples/secrets/db_dsn
chmod 600 examples/secrets/*
```
