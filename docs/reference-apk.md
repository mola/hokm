# The reference APK: what it actually is

`~/android/work/_سلطان_حکم_پاسور_بازی_myket.apk` was inspected read-only
(zip listing, manifest decode, DEX string extraction; nothing was written to
disk).

## Verdict

It is **not a Hokm game**. Package `ir.mservices.market`, version 10.3.9, label
`مایکت` — the Myket store client itself, signed by `O=M-Services, C=IR`. No Hokm,
Shelem or Pasur code, no card assets, no rooms, no tournaments, no coins. Strings
`حکم`, `پاسور` and `سلطان` do not appear.

If the real game APK shows up in `work/`, rerun the same inspection: it would
reveal the competitor's backend and UI patterns, which is useful for the
matchmaking and shop screens.

## What was still worth taking

### Myket billing contract (the payment phase depends on this)

- AIDL services: `InAppBillingService`, `AppLicensingService`,
  `InstallReferrerService`.
- Receiver actions: `ir.mservices.market.ping|purchase|getPurchase|skuDetail|consume`.
- Purchase UI: activity `ir.mservices.market.version2.activity.InAppPurchaseActivity`,
  triggered by `ir.myket.intent.action.PAY` (scheme `myket`, host `billing`).
- REST shapes: `{packageName}/purchases/skus`,
  `{packageName}/purchases/{purchaseToken}/consume`, `{packageName}/license`,
  `{packageName}/pre-approval`, `{packageName}/payment-configs/purchase-in-app`.
- Login: phone OTP through SMS Retriever, plus `{accountId}/{emailOrPhone}/pin`.

### Myket's own API conventions

A hardcoded base-URL pool with failover (`apiserver.myket.ir` →
`apiserver236` → `apiserver216`), a service→host routing map, Retrofit relative
paths, `Authorization` + `X-API-KEY` headers. This is the de-facto local
standard and matches what `server/internal/httpx` does, minus the failover pool,
which matters only once the API is hosted behind more than one address.

### Their stack, as a benchmark

Kotlin 2.2 / AGP 8.13 / Jetpack Compose / Hilt / Room / DataStore / Retrofit /
Media3 / Glide; Sentry for crashes (`senti.myket.ir`); Microsoft Clarity for
session replay; in-house SPIX analytics; FCM for push; bundled Persian fonts
(`vazirmatn`, `dorna`, `gohar`, `virgoul`).

Two useful confirmations: the store client ships **no ad SDK**, and it bundles
Vazirmatn — the same font this app plans to ship.

### Manifest details worth copying

`SCHEDULE_EXACT_ALARM`, `POST_NOTIFICATIONS`, FCM receiver, and a boot receiver
that reschedules alarms. That combination is exactly what tournament reminders
need on devices without Play Services; see the alarms section of the plan.
