# Your data: backups, updates and moving

**Backups are your own job.** Dogear is one program on one computer. Nobody else has
a copy of your recipes, and the author can't bring them back. Copy the data folder to
another device from time to time, and always before an update. Try once whether you
can restore it.

Everything is in the data folder (`/data` in the container):

| | |
|---|---|
| `dogear.db` | The database: recipes, links, drafts, and what is set in the app |
| `pictures/` | Cover pictures, and photos of recipes until their draft is saved |
| `snapshots/` | A copy of the database from each of the last 7 days, and `before-update.db` from before the last update that changed the database |
| `videos/` | Videos while an import needs them, otherwise empty |
| `certmagic/` | The certificate **with its private key**, if Dogear gets it by itself |
| `options.json` | In Home Assistant: the app's configuration **with all keys** |

On Windows, use the current PowerShell 7 or a Linux shell (WSL) for the commands
below. The older Windows PowerShell doesn't know `&&`.

- **Backup:** stop Dogear and copy the folder, or let Home Assistant do it. Treat
  the copy as a secret, because of the last two rows. The daily copies are on the
  same disk: they help after a mistake, not after a broken disk. With Docker
  Compose, this makes a copy in a new folder `backup`. If that
  folder exists already, nothing is copied, so that old and new files never mix.
  Rename the old one first:

  ```sh
  docker compose stop
  mkdir backup && docker compose cp dogear:/data/. ./backup
  docker compose start
  ```

- **Update:** make a backup, then run `docker compose pull` and
  `docker compose up -d`.
- **Move to another machine, or restore a backup:** put the data folder there
  and start the same image, or a newer one. A newer version can open older data,
  but not the other way round. With the folder `backup` next to `compose.yaml`,
  these commands work on a new machine and on the same one. **They replace the
  database that is there.** If there is no `backup`, or no `dogear.db` in it, your
  data stays as it is:

  ```sh
  docker compose create
  docker compose stop
  docker compose run --rm --entrypoint sh dogear -c 'rm -rf /data/restore'
  docker compose cp ./backup/. dogear:/data/restore && docker compose run --rm --entrypoint sh dogear -c 'cd /data && test -f restore/dogear.db || { rm -rf restore; echo "There is no dogear.db in this folder. Nothing was changed."; exit 1; }; rm -f dogear.db dogear.db-wal dogear.db-shm && mv restore/dogear.db* . && cp -r restore/. . && rm -rf restore'
  docker compose start
  ```

  Newer daily copies stay in `snapshots/`. Dogear deletes pictures that no recipe
  uses after a day.

- **Go back to a daily copy:** stop Dogear, delete `dogear.db`, `dogear.db-wal`
  and `dogear.db-shm`, copy the file you want from `snapshots/` to `dogear.db`,
  and start Dogear. Pictures are not in these copies. One that was deleted in the
  meantime stays gone. With `compose.yaml`, the second command lists the copies, and
  the third one takes the one that you name:

  ```sh
  docker compose stop
  docker compose run --rm --entrypoint sh dogear -c 'ls /data/snapshots'
  docker compose run --rm --entrypoint sh dogear -c 'cd /data && cp snapshots/dogear-2026-12-22.db new.db && rm -f dogear.db dogear.db-wal dogear.db-shm && mv new.db dogear.db'
  docker compose start
  ```

- **Export:** *Settings* → *Download ZIP* gives everything in a form that other
  programs can read: `dogear.json` and the pictures. It holds no keys or
  settings. This is the copy, and the way to another Dogear. *Download recipes* on the
  same page is only [for other apps](manual.md#take-recipes-to-another-app): it lacks the
  trash, drafts and links under *To review*, ratings and more.
- **Load a copy:** *Settings* → *Load a file* reads such a file back in, also into
  a new or another Dogear. It only adds what is missing: nothing is changed,
  deleted or added twice, not even what is in the trash. Links that were in the
  queue wait for a tap. A backup of the data folder is still the better way back,
  because it has the certificate and what is set in the app too.
- **Recipes from another app:** the same button takes them. See
  [Bring recipes from another app](manual.md#bring-recipes-from-another-app). There is no
  undo in Dogear. The way back is a backup from before, or a daily copy.

## Restore a Home Assistant backup on a computer with Docker

1. Download the backup in Home Assistant and unpack it **outside of any synced or
   shared folder**: `tar -xf backup.tar`. An encrypted backup needs its key first;
   Home Assistant can download it decrypted.
2. Inside is one archive per app. Unpack the one whose name ends in `_dogear`:
   `mkdir restored && tar -xzf ./*_dogear.tar.gz -C restored`. The data folder is
   `restored/data`.
3. Start Dogear with it. Without other settings it opens in browser-only mode:

   ```sh
   docker run --rm -p 127.0.0.1:8080:8443 -v "$PWD/restored/data:/data" \
     ghcr.io/tzdybel/dogear:latest
   ```

4. Open `http://localhost:8080`. Delete the unpacked files when you are done: they
   hold your keys.
