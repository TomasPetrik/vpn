# PetrikVPN monetisation plan

Status: **Not started.** Prices are chosen. Nothing in the app, API, or stores can charge yet.

Launch prices:

| Plan | Price | Monthly equivalent |
| --- | --- | --- |
| Premium monthly | $5.00 | $5.00 |
| Premium annual | $39.00 | $3.25 (35% below monthly) |
| Free | $0 | Germany only, after the gate in section 3 |

Reference book (the one to compare with after 90 days):

- 1,000 registered users, 50 paying, 950 free
- Paying mix: 25 monthly + 25 annual
- Servers: 4 VPS (Germany, USA, Russia, one extra) at €100/year each = €400/year = €33.33/month
- Illustrative rate: $1 = €0.92

Corrected reference revenue. The source sheet used €172.50 for the 25 + 25 mix. That is $187.50, which counts the annual plan as $2.50/month. At $39/year the annual half is 25 × $3.25 = $81.25, so:

| | Amount |
| --- | --- |
| 25 × $5 | $125.00 |
| 25 × $39 / 12 | $81.25 |
| Revenue equivalent | **$206.25 = €189.75** |
| Four VPS | −€33.33 |
| Result before store commission and tax | **€156.42/month (€1,877/year)** |

The sheet’s later rows (100, 200, 500, 1,000 paying users) scale the same €172.50 figure. Use **€3.795 per paying user per month** (€189.75 / 50) when those rows are recomputed. Those rows also assume the same four VPS and no extra traffic cost. That is a finance sketch, not a capacity plan. Bandwidth, backups, tax, support, and marketing stay outside it until section 8 is filled in from real invoices.

## How money is collected

Premium is an auto-renewable subscription sold with StoreKit on iOS and Play Billing on Android. Apple and Google are the merchant of record: they charge the card, remit VAT in the countries where they do that, and pay out proceeds.

The sheet’s 3% “payment fee” is a card-processor line. It is not the store commission. Enrol in the Apple Small Business Program and the Play 15% tier (both apply under $1 million/year). At 15% of the corrected reference revenue:

| | €/month |
| --- | --- |
| Revenue equivalent | 189.75 |
| Store commission (15%) | −28.46 |
| VPS | −33.33 |
| **Contribution** | **127.96** |

Annualised contribution at the reference book: about **€1,536**. Still positive with 50 paying users. At the standard 30% commission the same book is about **€99/month**. The 90-day review uses store proceeds, not list price × 0.97.

No card form and no Stripe checkout inside the app. A second billing path would be a different product and would not match App Store review for a subscription that unlocks the VPN.

## Completed

These already exist and the paid launch builds on them.

- [x] Device registration, opaque device token, user row per install path (ADR-0004). The subscription will attach to `users`, not to a new account system.
- [x] WireGuard peer provisioning and a working tunnel on the Germany VPS.
- [x] `GET /servers` and the client `VpnServer` model (id, name, country, status). No tier field yet.
- [x] Admin users, devices, peers, and RX/TX counters. This is the baseline for the bandwidth check.
- [x] Force upgrade, so a build that understands entitlements can be required.
- [x] Privacy policy and Terms for the current free app, with billing clauses explicitly deferred.
- [x] Store docs that keep the current release free and with no in-app purchases (`docs/ios_app_store_release.md`, `docs/store_compliance_checklist.md`).
- [x] Account tab shell. It shows “PetrikVPN PRO” and does not sell anything. The current release notes say not to ship that screen.
- [x] ADR-0004 already requires App Attest / Play Integrity, or real login, before payments.

## Definition of done

1. A free device can connect only to the free server. The API refuses a premium peer when `users` has no active entitlement.
2. Monthly ($5) and annual ($39) products are live on both stores, in one subscription group, with restore and cancel-in-store.
3. Renewal, expiry, refund, and billing-retry update the entitlement from store server notifications, not from the client.
4. Admin can see plan, store, expiry, and original transaction id, and can grant a comp.
5. After 90 days the admin report can recompute the reference table from proceeds, VPS invoices, and bandwidth.

The current free binary stays as it is. This plan is the following release.

## 1. Commercial rules to lock before code

- [ ] Confirm USD price points $5.00 and $39.00 exist for both stores. Use those exact points. Do not add a free trial or an intro price in v1; the reference book has neither.
- [ ] One subscription group, “PetrikVPN Premium”. Monthly and annual are the only products. Upgrading monthly → annual is allowed; downgrading annual → monthly takes effect at the next renewal.
- [ ] Family Sharing off. One subscription, up to **5 devices** on the same `user` once restore has linked them. A sixth device gets a clear error, not a new free user with premium access.
- [ ] Free tier: **Germany only**, one device, no time limit. Premium: all four locations and up to 5 devices. No speed cap in v1 (a limiter is a separate project and is not in the profit sheet).
- [ ] Proceeds currency is whatever the store pays. The €0.92 rate is only for the 90-day comparison, labelled as illustrative.
- [ ] Owner decision recorded: Small Business / Play 15% enrolment is part of launch, not a later optimisation.

## 2. Identity, before the first product

ADR-0004: a copied device identifier can take over a device row. That is accepted for a free app and is not acceptable once a row carries a paid entitlement.

- [ ] App Attest on iOS and Play Integrity on Android at register and at peer issue. Reject the peer request when attestation fails. Keep the existing device token as the API credential.
- [ ] Bind entitlement to `users.id` and to the store’s original transaction id. Reinstall calls Restore; the API moves the entitlement onto the new device token after the store receipt checks out. Do not key premium access off `installation_id` alone.
- [ ] Device cap (5) enforced when issuing a peer, counting active devices on that user.

## 3. Entitlement is a server fact

The paywall is display. Access is decided in `vpn-api` when a peer is created.

- [ ] Migration: `subscriptions` (user id, store `apple`|`google`|`comp`, product id, original transaction id, status, current period end, environment sandbox|production) and `vpn_servers.tier` `free`|`premium`.
- [ ] `GET /me` returns `plan` (`free`|`premium`), `renews_at`, `product_id`, and `device_limit`.
- [ ] `GET /servers` returns `tier` on each row. The app may hide or lock premium rows; the API still checks.
- [ ] Peer provisioning: `tier = premium` requires an entitlement with `status` in `active` or `grace` and `current_period_end` in the future. Otherwise `403` with a stable error code the paywall can read.
- [ ] Expiry job: when the period ends and no renewal notification arrived, set `expired` and revoke premium peers (existing `DELETE` peer path, or the same netlink removal the admin already uses).
- [ ] Comp grants from admin use `store = comp` and never a forged Apple transaction id.

## 4. Store products and the client

- [ ] App Store Connect: subscription group, monthly, annual, review screenshot of the paywall, Paid Apps agreement, tax, and banking already required by the free-release checklist.
- [ ] Play Console: the same two base plans on one subscription. Real-time developer notifications pointed at the API.
- [ ] App Store Server Notifications V2 pointed at the API. Verify JWS. Handle `SUBSCRIBED`, `DID_RENEW`, `EXPIRED`, `DID_FAIL_TO_RENEW`, `REFUND`, `REVOKE`, and price-change / renewal-status changes by updating `subscriptions` only.
- [ ] Flutter purchase flow on the Account tab (replace the placeholder copy). Show both prices, the $3.25/month equivalent, the 35% annual saving, and the renewal length. Restore and a link to the platform subscription management screen.
- [ ] Client sends the signed transaction to the API. The API validates with Apple or Google and only then writes the row. The app refreshes `GET /me` and unlocks the server list from that response.
- [ ] Sandbox test on a physical iPhone and a Play license-test Android account: buy monthly, buy annual, restore after reinstall, expire, refund, and a second device over the cap.

Apple’s auto-renewable subscription rules, already noted in `docs/backlog.md`, apply to this release: the paywall links to the privacy policy and the Terms of Use, and the same terms URL is in the App Store description or the EULA field.

## 5. Four servers, with the cost kept visible

Today production is one Germany endpoint. The €33.33/month line is four servers, including the ones that do not exist yet.

- [ ] Bring up USA, Russia, and the fourth location the same way as Germany: own `wg` interface, own wstunnel listener, row in `vpn_servers`. Germany stays `tier = free`. The other three are `tier = premium`.
- [ ] Confirm the Russia location is lawful to rent, pay, and advertise from Slovakia before it is offered in the client. If it is not, the fourth slot stays premium and the VPS count in the profit sheet drops with it.
- [ ] Per-server bandwidth and the host’s included quota recorded in admin (the RX/TX sync already running every 15s is the source). Alert when a server crosses 70% of its included traffic, because the profit sheet treats traffic cost as zero.
- [ ] Backups: say whether each VPS snapshot is inside the €100/year or an extra invoice. Add the extra to the 90-day sheet if it is extra.

## 6. Legal and store listings for the paid release

The free-release texts stay in force until this release.

- [ ] Terms: auto-renewal, price, period, how to cancel (store settings, at least 24 hours before renewal), refunds handled by Apple and Google, what Premium unlocks, the 5-device cap, and acceptable use unchanged.
- [ ] Privacy policy: subscription status and store transaction id are processed to provide the paid plan; card numbers are not collected; Apple and Google are the payment processors. No new analytics SDK. The 90-day figures come from the admin database and store financial reports.
- [ ] App Privacy and Play Data safety updated to match that policy, including purchase history held for the entitlement.
- [ ] Paywall and App Store metadata follow the subscription disclosure rules (length, price, cancel). Remove the “no IAP / do not ship the Account screen” checks from the release checklist for this binary only.
- [ ] Slovak / EU consumer terms reviewed for a digital subscription sold through the stores (withdrawal, pre-contract information). The stores’ checkout covers much of this; the Terms still have to match what the app does.

## 7. Admin and the 90-day review

- [ ] User detail shows plan, store, product, status, period end, original transaction id, and device count.
- [ ] Report, first-party only: registered users, paying users, monthly vs annual mix, comps, new and expired in the period, proceeds imported from the store financial report, VPS invoices, bandwidth per server against quota.
- [ ] A one-page comparison against the reference book: revenue equivalent, store commission, VPS, and contribution. Leave blank lines for backups, tax that did not go through the store, support time, and marketing, which the profit sheet called out and does not currently subtract.
- [ ] Review date set at launch + 90 days. Decide then whether $5 / $39 stays, from actual mix and actual traffic. Do not change prices before that review unless a server bill breaks the €100/year assumption.

## 8. Costs the contribution number does not include

Track these in the 90-day report. Do not fold them into the code as if they were zero.

- [ ] Bandwidth overage above each VPS plan.
- [ ] Snapshots and off-site backups, if not inside €100/year.
- [ ] Tax that is not already taken before the store payout.
- [ ] Support time and any paid tooling.
- [ ] Marketing. The reference book is 5% conversion (50 / 1,000) with no acquisition cost.

## Work order

1. Section 1 decisions and section 2 attestation.
2. Section 3 schema and peer gate, with comps only, so premium can be tested before the stores approve the products.
3. Section 5 servers, Germany free and the others premium.
4. Section 4 store products, notifications, and the Account paywall.
5. Section 6 legal texts published before the binary that sells is submitted.
6. Section 7 report in place on launch day, reviewed on day 90.
