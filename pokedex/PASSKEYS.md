# Passkeys in this project

How admin login works here, explained from scratch. (RP stands for Relying party)

## 1. The big idea

With a **password**, you and the server both know a secret, and you type it in to prove who you are.

With a **passkey**, nobody types or shares a secret. Instead:

1. Your device makes a **pair of keys**: a *private key* and a *public key*.
2. The **private key stays inside your device** (Touch ID / security key / phone) and never leaves.
3. The **public key is given to the server once**. It is not secret, so it is fine if it leaks.
4. To log in, the server asks the device to **sign** something. The server then checks the signature using the public key.

```mermaid
flowchart LR
    subgraph Device["Your device (Touch ID)"]
        PRIV["PRIVATE key<br/>never leaves the device"]
    end
    subgraph Server["Go backend + database"]
        PUB["PUBLIC key<br/>stored in webauthn_credentials"]
    end
    PRIV -. "makes signatures" .-> SIG(["signature"])
    SIG --> PUB
    PUB -- "checks: is this signature genuine?" --> OK{{"yes / no"}}
```

That is all a passkey is. The rest of this document explains the two parts that feel like magic: **how a public key can check a private key's signature** (section 2) and **what the challenge is** (section 3).

## 2. How can the public key check what the private key made?

Common confusion: "public key encrypts, private key decrypts". That is *encryption*. Signing is a different use of the same kind of key pair, with two separate operations:

```mermaid
flowchart LR
    subgraph SIGN["SIGN (only the device can do this)"]
        direction LR
        A1["message"] --> S["sign"]
        A2["PRIVATE key"] --> S
        S --> SG1["signature"]
    end
    subgraph VERIFY["VERIFY (anyone with the public key)"]
        direction LR
        B1["message"] --> V["verify"]
        B2["signature"] --> V
        B3["PUBLIC key"] --> V
        V --> R{{"valid or not valid"}}
    end
    SG1 -. "sent to the server" .-> B2
```

Verifying does **not** "decrypt" the signature or reveal the private key. It runs a maths check on three things (public key, message, signature). The two keys are created together so that this check only passes when the signature was produced by the matching private key, for exactly this message.

Think of a **personal stamp**:

- The stamp (private key) is the only thing that can make the stamp impression (signature).
- The public key is like a precise description of what the impression of *your* stamp looks like. Anyone holding it can check "yes, this impression came from that stamp", but a description cannot be used to make a new impression.

Three properties make this work:

| Property | Meaning |
|---|---|
| Can't go backwards | Knowing the public key does not let you work out the private key |
| Tied to the message | Change one character of the message and the same signature is now invalid |
| Tied to the key | A signature made by any other private key fails the check |

(In this project the maths is **ECDSA on the P-256 curve with SHA-256**, called `ES256` and written as `-7` in the data. You never have to touch it: the `go-webauthn` library does it.)

## 3. What is the challenge?

The **challenge** is a random number the server invents *for each* login attempt. The server says: **"sign this specific number"**.

Why not just have the device sign something fixed, like "I am admin"? Because of **replay**:

```mermaid
sequenceDiagram
    participant A as Attacker
    participant G as Go backend
    participant D as Real admin device
    Note over D,G: Monday, a normal login
    G->>D: sign challenge AAAA
    D->>G: signature of AAAA (valid)
    Note over A: attacker records this whole exchange
    Note over A,G: Tuesday, the attack
    A->>G: login please
    G->>A: sign challenge BBBB (new random number)
    A->>G: replays the recorded signature of AAAA
    G-->>A: rejected. The signature is for AAAA, not BBBB
```

So the challenge proves **freshness**: "this signature was made *just now*, for *this* login attempt". It is a one-time value:

- random, never used before
- the server remembers it for **5 minutes** (`challenge_store.go`) and **deletes it as soon as it is used**
- it is **not secret**. The browser and an eavesdropper can see it. That is fine. Its job is to be new, not hidden.

The server must remember the challenge it issued, because it later compares it with the one that comes back *inside the signed data*. If the server didn't remember it, an attacker could pick a challenge they already have a recorded signature for.

### What exactly gets signed?

Not just the challenge. The device signs this bundle:

```
signature = sign( privateKey,  authenticatorData  +  SHA256(clientDataJSON) )
```

| Part | Contains | Protects against |
|---|---|---|
| `clientDataJSON` | the **challenge**, the website **origin**, and `type` (`webauthn.get` = login, `webauthn.create` = registration) | replay, fake websites, mixing up a login with a registration |
| `authenticatorData` | hash of the site's domain (`rpIdHash`), the "user was present / verified" **flags**, a usage **counter** | signing for the wrong site, skipping Touch ID |

Example, decoded from a real registration (values replaced):

```json
// clientDataJSON
{
  "type": "webauthn.create",
  "challenge": "kP3w9xQ2mZ1vB7nLs8Tt0aYhR4cEoUfJdXiGqNyVeWk",
  "origin": "http://localhost:8082"
}
```

```
// authenticatorData
rpIdHash : 49960de5880e8c687434170f...   = SHA-256("localhost")   (matches!)
flags    : 01000101  -> user present, user verified, contains a new credential
signCount: 0
```

## 4. Who checks what?

| Who | Role | What it checks |
|---|---|---|
| **Authenticator** (Touch ID, key) | holds the private key | only signs for the domain the key was created for, and only after Touch ID/PIN |
| **Browser** | the middleman you can trust | writes the **real** page origin into `clientDataJSON` (a web page cannot lie about it), refuses if the server's `rpId` is not the current domain |
| **React app** (our code) | **courier only** | checks nothing security-related. It passes the options to the browser and passes the result back to the server. It never sees the private key |
| **Go backend** (`go-webauthn`) | **the only decision maker** | every check in the lists below |

The golden rule: **the frontend can't be trusted, so it makes no decisions.** Everything is verified again on the server.

## 5. Registration (creating a passkey)

Goal: the server gets to know your **public key**.

```mermaid
sequenceDiagram
    autonumber
    participant R as React app
    participant D as Browser + Touch ID
    participant G as Go backend
    R->>G: POST /api/auth/register/begin<br/>header X-Setup-Token
    Note over G: checks the setup token<br/>makes a challenge + a user id<br/>remembers them for 5 minutes
    G-->>R: options (incl. challenge)<br/>+ cookie webauthn_challenge
    R->>D: navigator.credentials.create(options)
    Note over D: you touch Touch ID<br/>device creates a NEW key pair<br/>for the domain localhost
    D-->>R: credential: new PUBLIC key,<br/>signed clientDataJSON, ...
    R->>G: POST /api/auth/register/finish<br/>body = that credential
    Note over G: runs the checks (below)<br/>stores admin + public key
    G-->>R: 201 {"username":"admin"}
```

### Step 1: `register/begin`

```http
POST /api/auth/register/begin
X-Setup-Token: <your ADMIN_SETUP_TOKEN>
```

Response (`200`):

```http
Set-Cookie: webauthn_challenge=<random id>; Path=/api/auth; Max-Age=300; HttpOnly; SameSite=Lax
Content-Type: application/json
```

```json
{
  "publicKey": {
    "rp":   { "id": "localhost", "name": "Pokédex" },
    "user": { "id": "<64 random bytes>", "name": "admin", "displayName": "admin" },
    "challenge": "05BPyl8uFuBHEuNlox7jJoaZgz4iLJN9nzIH4-teiCs",
    "pubKeyCredParams": [ { "type": "public-key", "alg": -7 }, { "type": "public-key", "alg": -35 } ],
    "timeout": 300000,
    "authenticatorSelection": {
      "residentKey": "required",
      "requireResidentKey": true,
      "userVerification": "required"
    }
  }
}
```

| Field | Meaning |
|---|---|
| `rp.id` | the domain this passkey is tied to (`localhost`) |
| `user.id` | random id of the *account* (the "user handle"), not a name or email |
| `challenge` | the fresh random number to be signed |
| `pubKeyCredParams` | key types the server accepts. `-7` (ES256) first |
| `residentKey: required` | make it a real **passkey**, one the browser can list later without a username |
| `userVerification: required` | Touch ID / PIN must be used, not just a tap |

The cookie holds only a random **id** pointing at the challenge the server remembered. It is not a secret and not a login.

### Step 2: in the browser (`frontend/src/api.ts`)

```ts
const credential = await navigator.credentials.create({
  publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(publicKey),
});
```

The browser shows the Touch ID prompt. The device creates the key pair and returns the result.

### Step 3: `register/finish`

```http
POST /api/auth/register/finish
Cookie: webauthn_challenge=<random id>
Content-Type: application/json
```

```json
{
  "id": "<credential id, base64url>",
  "type": "public-key",
  "authenticatorAttachment": "platform",
  "response": {
    "clientDataJSON":    "eyJ0eXBlIjoid2ViYXV0aG4uY3JlYXRlIiwi...",
    "attestationObject": "o2NmbXRkbm9uZWdhdHRTdG10oGhhdXRoRGF0YVik...",
    "authenticatorData": "SZYN5YgOjGh0NBcPZHZgW4_krrmihjLH...",
    "publicKey":         "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE...",
    "publicKeyAlgorithm": -7,
    "transports": ["internal"]
  },
  "clientExtensionResults": {}
}
```

The important new thing is the **public key** (inside `attestationObject` / `publicKey`). The server checks:

1. The cookie points to a challenge we issued, not expired, not used before (then it's deleted).
2. `clientDataJSON.type` is `webauthn.create`.
3. `clientDataJSON.challenge` equals the challenge we issued.
4. `clientDataJSON.origin` equals `WEBAUTHN_ORIGIN` (`http://localhost:8082`).
5. `rpIdHash` equals `SHA-256("localhost")`.
6. The flags say the user was present **and** verified.

Then it saves the public key. Response: `201 {"username":"admin"}`.

At registration the server does **not** check a signature with a stored key, because there is no stored key yet. It simply records the new public key. The key gets its first real test at the first login.

## 6. Login

Goal: prove you hold the private key that matches the stored public key.

```mermaid
sequenceDiagram
    autonumber
    participant R as React app
    participant D as Browser + Touch ID
    participant G as Go backend
    R->>G: POST /api/auth/login/begin
    Note over G: makes a random challenge<br/>remembers it for 5 minutes
    G-->>R: challenge + rpId<br/>+ cookie webauthn_challenge
    R->>D: navigator.credentials.get(options)
    Note over D: shows your passkeys for localhost<br/>you pick one + Touch ID<br/>PRIVATE key signs: authenticatorData + hash of clientDataJSON
    D-->>R: signature + clientDataJSON + authenticatorData + userHandle
    R->>G: POST /api/auth/login/finish<br/>body = that result
    Note over G: runs the checks (below)<br/>PUBLIC key verifies the signature<br/>creates a session
    G-->>R: 200 + cookie session
```

### Step 1: `login/begin`

```http
POST /api/auth/login/begin
```

Response (`200`), real output from this backend:

```http
Set-Cookie: webauthn_challenge=<random id>; Path=/api/auth; Max-Age=300; HttpOnly; SameSite=Lax
```

```json
{
  "publicKey": {
    "challenge": "YCNuxATq1aDahTZapspaR2tWvm255cQtVRF0l4PFeo8",
    "timeout": 300000,
    "rpId": "localhost",
    "userVerification": "required"
  }
}
```

There is **no username and no list of allowed passkeys**. The browser looks in its own storage for passkeys belonging to `localhost` and lets you choose. That is what "discoverable" means.

### Step 2: in the browser

```ts
const credential = await navigator.credentials.get({
  publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(publicKey),
});
```

Touch ID prompt, and the **private key signs**. It never leaves the device. Only the signature does.

### Step 3: `login/finish`

```http
POST /api/auth/login/finish
Cookie: webauthn_challenge=<random id>
Content-Type: application/json
```

```json
{
  "id": "<credential id, base64url>",
  "type": "public-key",
  "authenticatorAttachment": "platform",
  "response": {
    "clientDataJSON":    "eyJ0eXBlIjoid2ViYXV0aG4uZ2V0Ii...",
    "authenticatorData": "SZYN5YgOjGh0NBcPZHZgW4_krrmihjLH...",
    "signature":         "MEUCIQDx3k...",
    "userHandle":        "<the 64-byte user id from registration>"
  },
  "clientExtensionResults": {}
}
```

`clientDataJSON` decodes to the same shape as before, but now with the new challenge and `"type": "webauthn.get"`:

```json
{ "type": "webauthn.get", "challenge": "YCNuxATq1aDahTZapspaR2tWvm255cQtVRF0l4PFeo8", "origin": "http://localhost:8082" }
```

What the server checks, in order:

| # | Check | Why |
|---|---|---|
| 1 | Cookie leads to an issued, unexpired, unused challenge | no replay |
| 2 | `type` is `webauthn.get` | a registration can't be passed off as a login |
| 3 | `clientDataJSON.challenge` **equals the challenge we issued** | the signature is fresh |
| 4 | `origin` equals `WEBAUTHN_ORIGIN` | not signed for a look-alike site |
| 5 | `rpIdHash` equals `SHA-256("localhost")` | made for our domain |
| 6 | flags: user present **and** verified | Touch ID really happened |
| 7 | `userHandle` finds the admin, `id` finds that passkey's **stored public key** | which key to check against |
| 8 | **`verify(publicKey, authenticatorData + SHA256(clientDataJSON), signature)`** | **the actual proof** that the private key signed this |
| 9 | counter did not go backwards | detects a cloned key |

Only if all pass does the server continue: it saves the updated credential JSON and creates a session.

Response (`200`):

```http
Set-Cookie: session=<random token>; Path=/; Expires=...; HttpOnly; SameSite=Lax
```
```json
{ "username": "admin" }
```

## 7. After login: the session

Passkeys only handle "who are you?". After that it's the usual cookie approach.

```mermaid
sequenceDiagram
    participant R as React app
    participant G as Go backend
    participant DB as sessions table
    R->>G: PUT /api/admin/pokemon<br/>Cookie: session=TOKEN (sent automatically)
    G->>DB: look up SHA-256(TOKEN), not expired?
    alt valid session
        DB-->>G: admin id
        G-->>R: 200 updated Pokémon
    else missing or invalid
        G-->>R: 401 authentication required
    end
```

- The cookie value is 32 random bytes. The database stores only its **SHA-256 hash**, so a leaked table can't be used to log in.
- `HttpOnly`: JavaScript cannot read it. `SameSite=Lax`: not sent on cross-site POST/PUT. `Secure` (HTTPS only) turns on with `APP_ENV=production`.
- Lasts 24 hours, or until `POST /api/auth/logout` deletes the row.
- The `RequireAdmin` middleware (`internal/auth/middleware.go`) is what protects `PUT /api/admin/pokemon`. The React guards only hide buttons.
- React asks `GET /api/auth/me` on page load to find out who is logged in (it can't read the cookie).

## 8. What is stored

| Table | Holds |
|---|---|
| `admins` | `username` (`admin`), `user_handle` (the 64 random bytes) |
| `webauthn_credentials` | `id` (credential id), `admin_id`, `credential` (JSON) |
| `sessions` | `token_hash`, `admin_id`, `expires_at` |

The `credential` JSON is the library's `webauthn.Credential` struct saved as-is (example from a real registration, values replaced):

```json
{
  "id": "<credential id, base64>",
  "publicKey": "pQECAyYgASFYI... (COSE-encoded public key)",
  "flags": { "userPresent": true, "userVerified": true, "backupEligible": false, "backupState": false },
  "transport": ["internal"],
  "authenticator": { "AAGUID": "<authenticator model id>", "attachment": "platform" },
  "attestationType": "none",
  "attestation": { "clientDataJSON": "...", "authenticatorData": "...", "publicKeyAlgorithm": -7 }
}
```

| Field | Meaning |
|---|---|
| `id` | the credential id, also in the `id` column (what we look up by) |
| **`publicKey`** | **the public key** (COSE format). Step 8 of login verifies against this |
| `flags.userPresent` / `userVerified` | touched / Touch ID or PIN checked |
| `flags.backupEligible` / `backupState` | can sync to other devices / is synced. **`false`: lives on this one device only** |
| `transport`, `authenticator.attachment` | `internal` / `platform` = built into this machine |
| `authenticator.AAGUID` | the authenticator *model*, not your individual device |
| `authenticator.signCount` | usage counter. Left out when 0, as many authenticators always report 0 |
| `attestationType: none` | we did not ask the device to prove its make and model |
| `attestation.*` | the raw registration data the library keeps; we don't use it |

At each login the JSON is re-saved so changes to the counter and flags are kept.

## 9. Reference

**Where the code is**

| What | File |
|---|---|
| Routes | `cmd/server/main.go` |
| HTTP handlers and the `/api/auth` routes | `internal/auth/handler.go` |
| `RequireAdmin` middleware | `internal/auth/middleware.go` |
| Cookies, error mapping | `internal/auth/helpers.go` |
| Ceremony logic, sessions | `internal/auth/service.go` |
| Remembered challenges (memory, 5 min) | `internal/auth/challenge_store.go` |
| SQL | `internal/repository/admin_repository.go`, `session_repository.go` |
| Browser side of the ceremonies | `frontend/src/api.ts` (`registerPasskey`, `loginWithPasskey`) |
| Login state and guard | `frontend/src/auth.tsx`, `components/RequireAdmin.tsx` |
| Pages | `pages/Register.tsx`, `Login.tsx`, `Admin.tsx`, `components/DescriptionEditor.tsx` |
| Tests (failure paths) | `internal/auth/handler_test.go` |

**Config**

| Variable | Default | Notes |
|---|---|---|
| `ADMIN_SETUP_TOKEN` | empty | needed to create the first admin. Empty disables registration |
| `WEBAUTHN_RP_ID` | `localhost` | the domain. **Changing it later invalidates every passkey** |
| `WEBAUTHN_ORIGIN` | `http://localhost:8082` | must exactly match the URL in the browser |

Open the app at `http://localhost:8082`, not `127.0.0.1`. `localhost` counts as secure, so passkeys work without HTTPS in development.

**Why the setup token:** otherwise anyone reaching `register/begin` could create the first admin. After an admin exists, only a logged-in admin may add another passkey (`/admin`), and the existing ones are sent as `excludeCredentials` so the same device can't be added twice.

**If you lose access:** `DELETE FROM admins;` (this also removes passkeys and sessions), then register again with the setup token. A passkey with `backupEligible: false` is tied to one device, so add a second one (phone or security key) from `/admin`.

**Not done yet** (before a real deployment)

- HTTPS, a real `WEBAUTHN_RP_ID`/`ORIGIN`, `APP_ENV=production` for `Secure` cookies (compose doesn't pass `APP_ENV` yet).
- Rate limiting on `register/begin` and `login/*`.
- Challenges live in memory: fine for one backend instance, several would need a shared store.
- No page to list or revoke passkeys, no "sign out everywhere".
- Tests cover failure paths only; success paths need a real authenticator and were tested by hand.
- Remove `ADMIN_SETUP_TOKEN` from the environment once the first admin exists.
- Production needs a built frontend served by something like nginx, not the Vite dev server.
