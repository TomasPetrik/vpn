# Privacy Policy

**Effective date:** 23 December 2026  
**Last updated:** 23 December 2026  
**Service:** PetrikVPN mobile application (iOS and Android)  
**Operator:** Petrixon (“we”, “us”, “our”)  
**Privacy contact:** info@petrixon.com

> **VPN privacy commitment (Apple App Store Guideline 5.4).** We do not sell, use, or disclose to third parties user data obtained through the VPN for any purpose other than providing and securing the VPN service. The infrastructure providers we rely on are listed in Section 7. We otherwise disclose data only when required by law.

## 1. Who we are

PetrikVPN is operated by Petrixon. For privacy questions, data-access requests, or deletion requests, email **info@petrixon.com**.

Our VPN server is currently located in **Germany**. We will update this policy if we add other locations.

## 2. Scope and no accounts / no purchases

This Privacy Policy applies to the PetrikVPN mobile apps and the related VPN API and tunnel service. The current release:

- does not require a user account, email, or password;
- does not offer in-app purchases, subscriptions, or payments;
- does not include advertising SDKs or third-party marketing analytics SDKs.

On first launch the app creates an account-free device registration so we can provision a VPN configuration for that installation. That is not an end-user login account.

## 3. What we collect

We collect only what is needed to run and secure the VPN service.

### 3.1 Device and app information (sent to our API)

- **Installation ID** — a random UUID or a UUID derived from a device identifier, used to recognize the installation.
- **Optional device identifier** — when available from the OS/device APIs; on our servers we store only an HMAC hash of it, never the raw value.
- **Platform** — Android or iOS.
- **Device metadata** — manufacturer, model, OS version, and whether the device reports as physical.
- **App version metadata** — app version string and build number (used for force-upgrade / compatibility).
- **Timestamps** — registration time and last-seen time for the device record.

### 3.2 Authentication token

After registration we issue an opaque device token. The app stores it in the platform secure storage and sends it as a bearer token to our API. We store only a SHA-256 hash of the token on the server.

### 3.3 VPN technical configuration

- VPN public key generated on the device;
- assigned tunnel IPv4 address;
- technical connection stats we maintain for operations (handshake / byte counters, and time-bucketed transfer samples used for capacity charts).

### 3.4 Data stored only on your device

The app may keep local connection statistics and preferences on the device (for example session transfer counters shown in the UI). That local data does not leave the device unless you send it (for example via **Send diagnostic data** in Settings) or as otherwise described in this policy.

### 3.5 Limited server / API operational data

Our reverse proxy and API may process standard technical request metadata needed for security and reliability (for example IP address used to reach the API, approximate time, and rate-limiting signals). We store the public IP address and approximate country on your device record for security, abuse prevention, and support. We do not use this to build advertising profiles.

### 3.6 What we do not collect

- Name, email, phone number, postal address, or payment details;
- precise GPS location for the VPN product;
- address books, photos, microphone, camera, or health data;
- browsing history, DNS query logs, or packet payloads of VPN-tunneled traffic (see below).

### 3.7 Voluntary diagnostic reports

If you use **Send diagnostic data** in Settings, the app uploads a support report associated with your account-free device registration. A report may include:

- recent in-app connect / tunnel log lines;
- app version and build;
- device metadata already described in §3.1 (platform, model, OS, installation ID);
- VPN session state (connected/disconnected, peer server country/name, latency estimate, session byte counters);
- the public IP our API observes for that upload (and approximate country derived from that IP, when available).

We use these reports only to troubleshoot connectivity and support requests. They are **not** browsing history, DNS logs, or VPN packet payloads. Reports are stored on our servers linked to the device record for up to **30 days**, until you request deletion, or until the device record is removed under our retention rules below.

## 4. VPN traffic and what we do not log

PetrikVPN uses the **WireGuard** protocol over a **WebSocket/TLS** transport to create an encrypted tunnel between your device and our VPN server in Germany. When the VPN is connected, your device’s IP traffic is encrypted through that tunnel and then forwarded to the public internet.

For VPN-tunneled traffic we do not keep:

- destination website or IP browsing history logs;
- DNS query logs of tunneled traffic;
- packet payloads / content of your communications.

We keep per-device connection counters (handshake times and byte totals) as described in Sections 3.3 and 8. They are not sold and are not used for advertising.

## 5. How we use data

- to register the installation and issue a device token;
- to provision and update VPN peer configuration;
- to operate, secure, and troubleshoot the VPN service;
- to enforce app minimum-version / force-upgrade policies;
- to prevent abuse (for example blocking a device that violates the Terms);
- to receive and review voluntary diagnostic reports you submit from Settings for support and troubleshooting;
- to respond to your privacy requests and legal obligations.

We do not use the data for advertising, sale of personal data, or cross-app tracking.

## 6. Legal bases (EEA / UK / Switzerland)

Where GDPR (or UK GDPR) applies, we process data based on:

- **Contract / requested service** — providing the VPN you ask the app to connect;
- **Legitimate interests** — securing the service, preventing abuse, keeping the app compatible;
- **Legal obligation** — when we must respond to a binding legal request.

## 7. Sharing and processors

We do not sell user data obtained through the VPN, and we do not share it with advertisers, analytics companies or data brokers. We rely on these providers solely to operate the service:

- **Hostinger:** hosts our VPN server and API in **Germany**, where service data is stored.
- **Cloudflare DNS (1.1.1.1):** resolves DNS queries while the VPN is on. Cloudflare sees our VPN server's IP address as the source, not yours. We do not log these queries.
- **Websupport:** hosts petrixon.com and our email. It does not host the VPN service.

We otherwise disclose data only when required by applicable law or a binding legal request.

Apple and Google process app store data under their own policies.

## 8. Retention

We keep data only as long as needed for the purposes in this policy.

- **Client IP and country on the device record** — kept while the device is in active use (updated when the app talks to our API). If the device has not contacted our API for **30 days**, we clear these fields.
- **Voluntary diagnostic reports** — up to **30 days**, then deleted automatically.
- **Account-free device and VPN peer records** — kept while you use the service. If a device has not contacted our API for **12 months**, we delete the device registration, its peer configuration, and related server-side records (including usage samples linked to that device). The app may register again on next use.
- **Peer traffic sample counters** (capacity charts) — up to **365 days**.
- **Server access logs** (IP address, time, request) — deleted after **14 days** (web server log rotation on our VPS).
- **Local on-device data** — removed when you uninstall the app, except an identifier in the iOS Keychain, which may remain so the device can be recognized after reinstall.

You may ask us to delete your device record at any time (see §9). We aim to respond to deletion requests within **30 days**. Longer retention may apply only where we have a legal obligation.

## 9. Your rights and deletion

Depending on where you live, you may have rights to access, correct, delete, restrict, or object to certain processing, and to lodge a complaint with a supervisory authority (for example the Slovak Data Protection Office / your local EU authority).

Because there is no account login, deletion is handled by email or via **Request data deletion** in Settings (which opens a pre-filled message). Send a request to **info@petrixon.com** from a contact address you control and include:

- that the request concerns PetrikVPN data deletion;
- platform (iOS or Android);
- any device / installation identifiers you can find in the app (if shown), or approximate registration timing and device model to help us locate the record.

We may ask for limited additional information to verify that we are deleting the correct device record. We will not require you to create an account solely to exercise deletion rights.

If we already removed a device record under the **12-month inactivity** rule, there may be nothing left to delete; you can still contact us and we will confirm that.

## 10. Security

- VPN tunnel traffic is encrypted between the app and our VPN endpoint.
- Device tokens and VPN keys are handled as secrets; tokens are stored hashed at rest on the server.
- Raw optional device identifiers are not stored; only an HMAC is kept.
- No method of transmission or storage is 100% secure; use the service accordingly.

## 11. Children

PetrikVPN is not directed at children under 13 (or the higher age required in your country, such as 16 where applicable). We do not knowingly collect personal data from children. If you believe a child has used the service, contact us and we will delete related records.

## 12. International transfers

Service data is stored in **Germany**. DNS queries are resolved by Cloudflare's global network and may be processed outside the EEA.

## 13. Changes

We may update this Privacy Policy. The “Last updated” date above will change when we do. Material changes may also be communicated in the app or on petrixon.com/vpn.

## 14. Contact

Privacy questions and deletion requests:  
Email: **info@petrixon.com**  
Web: https://petrixon.com/vpn/