# Postman collection

For poking at the API by hand. It is not a test suite; behaviour is tested in Go
under `backend/internal/api`.

## Import

In Postman, choose **Import** and pick both files:

- `activity-library.postman_collection.json`
- `local.postman_environment.json`

Then select the `local` environment. It holds `baseUrl` and the login
(`loginEmail`, `loginPassword`), which default to the seed admin.

## Start the API

From the repository root, with `backend/.env` in place:

```sh
make seed
make run
```

## Run

Right-click the **Runner** folder, choose **Run folder** and keep the order. It
checks health and readiness, logs in, lists games and opens the first one, then
tries a malformed id and an unknown one. Only status codes are checked. Login is
a session cookie, which Postman's cookie jar keeps for you.

## Explore

The **Explore** folder has one request per remaining route. Send them one at a
time after **Runner > Log in**; do not run the folder, since several requests
change or delete data.

- The edit, publish and delete requests act on the game made by **Create draft**.
- **Upload image** needs a file picked in its Body tab.
- The invitation token is in the accept link that the API logs when an
  invitation is created; put it in the `invitationToken` collection variable.
- Requests marked **DESTRUCTIVE** remove data or change the login. `make seed`
  does not restore changed rows; `make db-reset` followed by `make seed` does,
  but it deletes all local data.
