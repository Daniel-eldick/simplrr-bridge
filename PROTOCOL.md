# Simplrr Bridge protocol — v1

The Simplrr web app (the brain) renders receipt bytes and sends them to the Bridge (the hands) on the same Windows PC. The Bridge never renders or changes a receipt.

- **Address**: `http://127.0.0.1:17777`, loopback only. The port is fixed: Simplrr's CSP and the adapter both pin it. If the port is taken, the Bridge exits with "port 17777 in use" and never tries another.
- **Every response** carries `X-Bridge-Version`. Every response to an allowed origin, success or error, carries `Access-Control-Allow-Origin: <that origin>` and `Vary: Origin`.
- **Every non-2xx response** has the body `{"delivery": "not_submitted" | "uncertain", "error": "<text>"}`, so a caller can always read a delivery value.

## Checks, in order

Every request passes all of these checks before any endpoint runs. A refusal never reaches the printer.

1. `Host` is `127.0.0.1:17777` or `localhost:17777`. Anything else gets **403**; this blocks DNS rebinding.
2. `Origin` is present and exactly on the allowlist. Anything else gets **403**, with no `Access-Control-*` headers.
   - Release build: `https://simplrr.app` only.
   - `-tags preview` build (attended pre-release test only, never for restaurants; its tray reads "TEST BUILD — not for restaurants"): also `https://resto-ease-ordering-git-develop-daniel-eldicks-projects.vercel.app`, the develop preview on the practice database.
   - `-tags dev` build: also `http://localhost:5173`. (The Phase 0 spike site was removed from every build.)
3. `OPTIONS` (CORS preflight) answers **204** with:
   - `Access-Control-Allow-Methods: GET, POST, DELETE`
   - `Access-Control-Allow-Headers: Authorization, X-Simplrr-Restaurant, Content-Type`
   - `Access-Control-Max-Age: 600`

   There is no `Access-Control-Allow-Private-Network` header: Chrome no longer needs it.

4. Endpoints marked _token_ need `Authorization: Bearer <device token>`. A missing, invalid or revoked token gets **401**.

## Endpoints

| Endpoint           | Auth                                    | Request                                                                                | Success                                        |
| ------------------ | --------------------------------------- | -------------------------------------------------------------------------------------- | ---------------------------------------------- |
| `GET /v1/health`   | origin                                  | —                                                                                      | 200 `{version, paired}`. Never the restaurant. |
| `POST /v1/pair`    | origin + pairing code                   | JSON `{code, restaurantId}`                                                            | 200 `{token}`                                  |
| `DELETE /v1/pair`  | token                                   | —                                                                                      | 204. The token stops working at once.          |
| `GET /v1/status`   | token                                   | —                                                                                      | 200 `{version, restaurantId, printer}`         |
| `GET /v1/printers` | token                                   | —                                                                                      | 200 `[{name, default, status}]`                |
| `POST /v1/print`   | token + `X-Simplrr-Restaurant` == bound | body = raw ESC/POS bytes (1 B–1 MiB); query `printer=<name>` (required), `copies=1..5` | 200 `{delivery: "submitted"}`                  |

On `GET /v1/status`, `printer` is the Windows default printer, or `""` if there is none. If the printers cannot be listed (for example the Print Spooler service is stopped), `GET /v1/status` and `GET /v1/printers` answer **502** `not_submitted`, never an empty result. On `GET /v1/printers`, `status` is always `""` in v1 (the printer list API used carries no status); it is reserved for a later version.

### Pairing

A pairing code exists only after the owner clicks **Pair new device** in the tray. The code:

- is 6 digits;
- lives 5 minutes;
- allows 5 wrong tries, after which the window closes and even the right code is refused.

| Situation                                   | Status |
| ------------------------------------------- | ------ |
| No window open, wrong code, or expired code | 401    |
| Empty `restaurantId`                        | 400    |

A successful pair returns a 32-byte random token, base64url without padding. The Bridge stores only its SHA-256, with the restaurant id, in `%LOCALAPPDATA%\SimplrrBridge\pairing.json`. Pairing again replaces the binding.

### Print outcomes

| Status | `delivery`      | When                                                                                                                                                                     |
| ------ | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 200    | `submitted`     | Every copy's bytes were written and every document ended.                                                                                                                |
| 400    | `not_submitted` | Copies outside 1–5 or not a number, no `printer`, or an empty body.                                                                                                      |
| 403    | `not_submitted` | `X-Simplrr-Restaurant` missing or not the bound restaurant.                                                                                                              |
| 404    | `not_submitted` | The printer is not installed.                                                                                                                                            |
| 413    | `not_submitted` | Body over 1 MiB (1,048,576 B).                                                                                                                                           |
| 502    | `not_submitted` | The printer could not be listed or opened, or copy 1 could not start. Nothing printed.                                                                                   |
| 502    | `uncertain`     | Anything failed after copy 1 started: a failed or short write, a failed end of document, or **any failure on copy 2+**. Paper may be out. **Never retry automatically.** |

**The caller's side** (the Simplrr adapter): a network-level `fetch()` rejection, or its own 10 s timeout on `POST /v1/print`, is `uncertain`. The browser cannot tell "refused" from "lost after sending".

## Job log

The job log is `%LOCALAPPDATA%\SimplrrBridge\jobs.log`, in JSONL format. Each line is `{jobId, at, printer, bytes, copies, delivery, error}`.

- It **never** holds receipt bytes, which contain customer names and phone numbers.
- It rotates to `jobs.log.1` at 5 MiB. Exactly two files are kept. If rotation is blocked (for example by antivirus), `jobs.log` keeps growing to at most 10 MiB rather than lose records.
- Error detail that is not shown to the page goes to `%LOCALAPPDATA%\SimplrrBridge\bridge.log`.
