Create the secret files used by the docker-compose examples (never commit them):

```bash
openssl rand -base64 24 > examples/secrets/admin_password
openssl rand -hex 16    > examples/secrets/db_password
# PostgreSQL:
echo "postgres://plenum:$(cat examples/secrets/db_password)@db:5432/plenum?sslmode=disable" > examples/secrets/db_dsn
# MariaDB (use this instead for docker-compose.mariadb.yml):
echo "plenum:$(cat examples/secrets/db_password)@tcp(db:3306)/plenum" > examples/secrets/db_dsn
chmod 600 examples/secrets/*
# The container runs as user 65532, and Compose mounts these files with
# their owner and mode unchanged: let that user read the ones Plenum reads.
sudo chown 65532:65532 examples/secrets/admin_password examples/secrets/db_dsn
```
