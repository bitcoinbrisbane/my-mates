# Running on the VM

Needs Docker with Compose 2.20 or later.

    cp .env.example .env    # then fill it in
    docker compose up -d --build

The API listens on `127.0.0.1:8080`. Put a web server with HTTPS in front that passes on `/graphql` and `/.well-known/apple-app-site-association`.

**Back up** each night, with a full path for the folder, and copy the files off the VM:

    ./backup.sh /var/backups/mates

**Restore** into an empty database:

    docker compose exec -T db pg_restore -U mates -d mates --no-owner --exit-on-error < file.dump

**Make someone an admin.** They sign up first, then:

    docker compose exec db psql -U mates -c "SELECT id, name, created_at FROM accounts ORDER BY created_at DESC LIMIT 10"
    docker compose exec db psql -U mates -c "UPDATE accounts SET admin = true WHERE id = '<id>'"

## Moving to managed Postgres

1. Stop the API so nothing changes: `docker compose stop api`
2. Run `backup.sh`, then restore the file into the managed database with `pg_restore`.
3. In `.env`, clear `COMPOSE_PROFILES` and set `DATABASE_URL`.
4. Run `docker compose up -d`, then check `curl 127.0.0.1:8080/healthz`.

Keep the old `db` container and its volume until you're happy with the new one.
