# NADI Agent Core — Checkpoint

Dokumen ini menggunakan metode append-only. Setiap sesi pekerjaan baru harus menambahkan entri di bagian paling bawah dan tidak boleh menimpa atau menghapus checkpoint sebelumnya.

---

## Entry 2026-12-21 — Pemisahan Runtime Agent Core dari Laravel Agent

**Status:** Selesai untuk lingkup refactor runtime dan registrasi Agent Core pada sesi ini. Pekerjaan distribusi/installer masih terbuka.

**Waktu penyelesaian:** 2026-12-21 20:08:41 WIB (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`  
**Commit kode terakhir yang diverifikasi:** `273915e05314e953f6fb919ed36118b743da03f2`

### Keputusan yang diterapkan

- Agent Core adalah producer telemetry host/server saja.
- Laravel application telemetry dikumpulkan dan dikirim langsung oleh NADI Laravel Agent, bukan oleh Agent Core.
- Registrasi Agent Core dan approval host scope berdiri sendiri.
- Registrasi baru tetap pending sampai admin Central menyetujui Agent Core.
- Agent Core tidak menggunakan enrollment token, bearer credential, Ed25519, signed Activation Grant, maupun Bridge handoff broker.

### Pekerjaan yang diselesaikan

1. Menambahkan builder registrasi Agent Core tanpa manifest aplikasi Laravel. Payload mengirim `agent.core_installed=true` dan `applications=[]`.
2. Menyesuaikan pemrosesan respons Central agar menerima status registrasi `pending` atau `approved`, termasuk registrasi Core tanpa aplikasi.
3. Mengubah status lokal menjadi `registered` setelah identitas Central berhasil disimpan, tanpa mengubah status approval Central.
4. Mengubah runtime gate agar matriks host hanya diizinkan ketika Agent Core berstatus approved dan installation_state installed.
5. Memisahkan runtime Agent Core dari collection Laravel application dan Bridge activation handoff. Runtime Core tidak lagi memanggil collector aplikasi atau memublikasikan state aktivasi Bridge.
6. Menonaktifkan jalur CLI lama untuk provisioning helper dan handoff broker. CLI yang tersisa untuk registrasi adalah `nadi-agent --enroll`.
7. Menghapus konfigurasi handoff socket yang tidak lagi digunakan.
8. Memperbarui systemd unit agar Agent Core tidak bergantung pada service handoff broker dan tidak lagi membutuhkan activation public key.
9. Menghapus systemd unit root-owned handoff broker.
10. Menambahkan/memperbarui test untuk registrasi Core tanpa aplikasi, retry request yang idempotent, respons pending, host approval gate, dan pemulihan identitas Core tanpa aplikasi.
11. Memperbarui README serta runtime/installation contract agar status implementasi dan batas tanggung jawab sesuai keputusan teknis terbaru.

### Verifikasi

GitHub Actions — [Go validation run #834](https://github.com/simfinance/nadi-agent/actions/runs/50807268421)

Hasil seluruh tahapan pada commit kode di atas: **success**.

- gofmt
- Unit tests
- Root-owned provisioning directory ancestry test
- Race tests
- go vet
- Linux AMD64 build
- Linux ARM64 build

### Pekerjaan yang belum selesai

- Penghapusan menyeluruh kode legacy provisioning/helper dan package handoff lama yang sudah tidak dipanggil oleh jalur runtime baru.
- Implementasi `install.sh` standalone.
- Implementasi release workflow untuk binary Linux AMD64 dan ARM64.
- Publikasi GitHub Release assets dan file SHA-256 checksum.
- Fresh-install, repeat-install, update, uninstall, dan preserve-state validation pada host Ubuntu/systemd disposable.
- Validasi end-to-end terhadap Central aktual setelah approval admin, termasuk penerimaan matriks host langsung.
- Perintah instalasi satu baris tetap merupakan target dokumentasi dan belum boleh dianggap siap digunakan sampai seluruh release gate tersebut lulus.

### Langkah berikutnya

1. Tuntaskan pembersihan kode provisioning lama yang bertentangan atau tidak lagi diperlukan.
2. Pastikan runtime Core hanya menjalankan host collectors, control polling, bounded spool, dan direct Central telemetry.
3. Setelah runtime bersih dan teruji, implementasikan release workflow AMD64/ARM64.
4. Implementasikan installer standalone idempotent, systemd service non-root, konfigurasi Central, dan registrasi pending.
5. Lakukan validasi instalasi dan integrasi langsung dengan Central sebelum menyatakan installer tersedia.

---

## Koreksi append-only — referensi verifikasi dan timestamp

- Nomor GitHub Actions run yang benar untuk URL verifikasi di atas adalah **#850** (bukan #834). Run #850 berakhir dengan status `success`.
- Timestamp commit yang menyimpan checkpoint ini: **2026-12-21 20:08:51 WIB (UTC+07:00)**.

---

## Entry 2026-12-22 — Host-only runtime cleanup, release pipeline, dan installer standalone

**Status:** Implementasi source selesai untuk tahap ini; CI validasi main branch lulus. Publikasi release dan validasi host nyata masih terbuka.

**Waktu penyelesaian:** 2026-12-22 06:03:56 WIB (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`  
**Commit implementasi terakhir yang tervalidasi:** `d93059d4e372e2f3105e9b24a6d3207868f3395f`

### Pekerjaan yang diselesaikan

1. Menghapus legacy privileged provisioning helper beserta command `nadi-provision` dan seluruh package `internal/provision`.
2. Menghapus Laravel Bridge handoff broker, client, service unit, dan package terkait.
3. Menghapus Laravel application collector, application spool, application log adapter, dan test yang hanya relevan untuk jalur relay lama.
4. Mempertahankan durable log deduplication yang masih dipakai oleh Nginx host-log collector.
5. Menyederhanakan Agent Core runtime menjadi host producer: host metrics, Nginx logs, Central control polling, bounded spool, dan direct Central telemetry.
6. Membatasi telemetry delivery Agent Core pada host/server scope. Pending legacy application-scope batch dibuang dan tidak diteruskan.
7. Memperketat batas jumlah record batch host agar tidak melewati batas maksimum saat mengirim Nginx log entries.
8. Membuat registrasi `nadi-agent --enroll` idempotent untuk pemanggilan berulang. Status registered dengan identitas/poll URL yang tidak lengkap ditolak agar tidak menyamarkan state yang rusak.
9. Menambahkan `ExecStartPre=/opt/nadi/bin/nadi-agent --enroll` pada systemd service. Service dapat mencoba ulang registrasi pending ketika restart tanpa membuat registrasi duplikat setelah berhasil.
10. Menambahkan `install.sh` standalone untuk Ubuntu/systemd AMD64 dan ARM64. Installer memverifikasi SHA-256, membuat akun non-root, memasang service, menjaga konfigurasi/identity/spool saat update, serta menyediakan mode `--update`, `--status`, dan `--uninstall`. Uninstall mempertahankan konfigurasi dan data lokal secara default.
11. Menambahkan GitHub Actions release workflow berbasis tag `v*`, dengan unit/race tests, `go vet`, build Linux AMD64/ARM64, version stamping, dan asset `SHA256SUMS`. Tag dengan suffix hyphen dipublikasikan sebagai prerelease.
12. Menambahkan validasi sintaks installer `bash -n install.sh` ke workflow CI.
13. Memperbarui README, runtime contract, installation/release contract, dan supported-platform documentation. Installer telah ditandai executable (mode 100755).

### Verifikasi CI

GitHub Actions — [Go validation run #887](https://github.com/simfinance/nadi-agent/actions/runs/50920564715)

Run pada commit `d93059d4e372e2f3105e9b24a6d3207868f3395f` berakhir **success**.

- Installer shell syntax (`bash -n`): lulus.
- gofmt: lulus.
- Unit tests: lulus.
- Race tests: lulus.
- go vet: lulus.
- Linux AMD64 build: lulus.
- Linux ARM64 build: lulus.

### Pekerjaan yang belum selesai / release gates

- Release workflow belum dijalankan dengan tag baru; belum ada binary dan checksum yang diterbitkan oleh workflow baru.
- Release assets lama berasal dari arsitektur provisioning yang sudah dipensiunkan. Assets tersebut tidak boleh digunakan oleh installer baru.
- Belum dilakukan fresh install, repeat install, update, uninstall, dan preserve-state test pada disposable Ubuntu/systemd host.
- Belum dilakukan validasi end-to-end dengan NADI Central aktual: registrasi pending, admin approval, control poll setelah approval, dan penerimaan telemetry host langsung.
- Karena release assets kompatibel belum diterbitkan dan validasi host nyata belum selesai, perintah `curl .../install.sh | sudo bash` belum boleh dipromosikan sebagai instalasi produksi yang siap digunakan.
- GitHub Release workflow telah ditambahkan ke source, tetapi hasil build dan publikasi tag belum terverifikasi melalui release run.

### Langkah berikutnya

1. Review script installer pada disposable Ubuntu AMD64 dan ARM64, termasuk kondisi Central tidak tersedia saat instalasi.
2. Jalankan release workflow pada tag kandidat yang disetujui setelah validasi host.
3. Periksa binary, version output, nama asset, dan checksum yang dipublikasikan.
4. Uji fresh install dan upgrade dari instalasi legacy tanpa menghapus identity/spool secara tidak sengaja.
5. Uji registrasi pending hingga admin Central approve, lalu pastikan host telemetry diterima Central dan tetap berhenti saat approval dicabut.
6. Setelah seluruh release gate lulus, baru umumkan perintah instalasi satu baris sebagai jalur produksi.

---

## Koreksi append-only — timestamp commit checkpoint

Timestamp commit GitHub yang menyimpan entry di atas adalah **2026-12-22 06:04:08 WIB (UTC+07:00)**. Timestamp ini menjadi waktu penyimpanan checkpoint yang otoritatif.


---

## Entry 2026-12-23 — Cross-repository Agent Core approval lifecycle coverage

**Status:** Test coverage added in Central; CI validation is still running. No release tag or installer publication was performed.

**Waktu pencatatan:** 2026-12-23 05:36:00 WIB (UTC+07:00)

**Repository utama:** `simfinance/nadi-agent`  
**Commit Agent Core yang menjadi baseline:** `f491d447e3c38721cd3588563f1f137d3aa1c486`

### Pekerjaan yang diselesaikan

1. Memeriksa ulang commit terbaru pada Agent Core, Central, dan Laravel Agent agar pekerjaan yang sudah selesai tidak diulang.
2. Memverifikasi CI terakhir Agent Core pada commit `f491d447e3c38721cd3588563f1f137d3aa1c486`: **success**.
3. Memverifikasi CI terakhir Central sebelum perubahan: **success**.
4. Memverifikasi CI terakhir Laravel Agent: **success**.
5. Menambahkan feature test baru di Central untuk jalur Agent Core-only:
   - Enrollment Agent Core tanpa aplikasi Laravel.
   - Control Poll saat status masih pending.
   - Penolakan host telemetry sebelum approval.
   - Approval oleh administrator Central.
   - Control Poll setelah approval.
   - Penerimaan host telemetry langsung oleh Central.
   - Penolakan telemetry setelah Agent Core disuspend.
6. Test baru disimpan di `tests/Feature/AgentCoreApprovalTelemetryLifecycleTest.php` pada repository Central.
7. Commit test Central: `4cabb1eb63e92368e2a72a102306ddbf29dec009`.
8. Koreksi namespace PHP pada test: `a9a3510f2c5eae3e7568b95032267657d279d9c3`.

### Status CI saat checkpoint ini dibuat

- Agent Core main CI: success pada run [#50921042795](https://github.com/simfinance/nadi-agent/actions/runs/50921042795).
- Central CI untuk commit koreksi test `a9a3510f2c5eae3e7568b95032267657d279d9c3`: masih berjalan pada run [#51188344388](https://github.com/simfinance/nadi-central/actions/runs/51188344388).
- Laravel Agent CI: success pada run [#50805731121](https://github.com/simfinance/nadi-laravel-agent/actions/runs/50805731121).

### Pekerjaan yang masih terbuka

1. Menunggu dan menindaklanjuti hasil Central CI untuk test lifecycle Agent Core-only.
2. Menyelesaikan pemeriksaan kontrak runtime Agent Core terhadap enrollment, Control Poll, dan telemetry endpoint Central.
3. Menuntaskan validasi installer otomatis yang dapat dilakukan tanpa host target, termasuk failure handling saat release asset atau Central tidak tersedia.
4. Menjalankan release workflow hanya setelah release gate siap; belum membuat tag baru atau menerbitkan release kompatibel.
5. Validasi install/update/uninstall dan preserve-state pada disposable Ubuntu AMD64/ARM64 tetap menjadi release gate terakhir sebelum instalasi pengguna.
6. Validasi end-to-end pada Central aktual setelah approval admin tetap diperlukan sebelum menyatakan instalasi siap produksi.

### Batasan keputusan

Tidak ada tag release, GitHub Release, atau perintah instalasi produksi yang dipromosikan pada sesi ini. Release lama tetap tidak kompatibel dengan installer baru. Pengujian instalasi oleh pengguna tetap ditahan sampai seluruh pemeriksaan pra-instalasi selesai.


---

## Entry 2026-12-23 — Installer release preflight dan hasil lifecycle CI Central

**Status:** Installer preflight diperbaiki; CI Agent Core untuk commit terbaru sedang berjalan saat checkpoint ini ditulis. Central lifecycle CI sudah lulus.

**Waktu pencatatan:** 2026-12-23 09:28 WIB (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Pekerjaan yang diselesaikan

1. Memeriksa ulang hasil CI lintas repository:
   - Agent Core checkpoint sebelumnya lulus.
   - Laravel Agent CI pada commit `92d9143508c1210544226c4326d8016998b79213` lulus.
   - Central CI pada commit `a9a3510f2c5eae3e7568b95032267657d279d9c3` lulus.
2. Memastikan kontrak Control Poll Agent Core cocok dengan Central: endpoint, envelope JSON, status agent, serta Control Poll tanpa aplikasi Laravel.
3. Memastikan payload telemetry Agent Core cocok dengan validasi Central: batch UUID, record UUID, stream host, sequence, timestamp, data, dan `application_id=null`.
4. Memperbaiki urutan installer agar release binary diunduh dan checksum diverifikasi sebelum membuat akun sistem atau direktori state/configuration. Jika release asset tidak tersedia atau checksum tidak valid, installer berhenti sebelum membuat akun dan state Agent.
5. Menambahkan batas waktu koneksi 10 detik dan batas waktu transfer 120 detik untuk kedua download asset release agar kegagalan jaringan tidak menggantung tanpa batas.
6. Menjaga alur instalasi yang disetujui: release binary diverifikasi, kemudian akun non-root dan direktori runtime disiapkan, lalu systemd service dipasang.

### Commit

- Installer preflight dan timeout: `d714927e3b8f6bbd87868334b2224787285c2d7f`.

### Verifikasi

- Central lifecycle feature test lulus pada [Central CI run #51188344388](https://github.com/simfinance/nadi-central/actions/runs/51188344388).
- Agent Core CI untuk commit `d714927e3b8f6bbd87868334b2224787285c2d7f` berjalan pada [Agent Core CI run #51228645959](https://github.com/simfinance/nadi-agent/actions/runs/51228645959) saat checkpoint ini dibuat.

### Pekerjaan yang masih terbuka

1. Menunggu hasil CI Agent Core untuk perubahan installer.
2. Menambahkan/menyelesaikan automated validation yang dapat dilakukan tanpa host target untuk installer dan artefak release.
3. Memastikan release workflow menghasilkan binary AMD64/ARM64 dan checksum yang dapat diverifikasi.
4. Menjalankan install/update/uninstall dan preserve-state pada disposable Ubuntu AMD64/ARM64.
5. Memvalidasi Central aktual: enrollment pending, approval admin, telemetry host diterima, dan telemetry berhenti setelah suspend.
6. Tidak menerbitkan tag atau release kompatibel sebelum release gates di atas terpenuhi.

### Batasan keputusan

Tidak ada release tag atau publikasi binary pada sesi ini. Pengujian instalasi pengguna tetap ditahan sampai validasi pra-instalasi dan release candidate selesai.


---

## Entry 2026-12-26 — Release artifact validation without publishing

**Status:** Workflow update committed. Automated validation on the main branch is pending; no release tag or public release was created.

**Waktu pencatatan:** 2026-12-26 14:46 WIB (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Pekerjaan yang diselesaikan

1. Memeriksa ulang hasil CI terbaru Agent Core dan Central; keduanya berstatus success. Laravel Agent tidak memiliki commit baru sejak baseline CI terakhir yang sudah lulus.
2. Memperbarui `.github/workflows/release.yml` agar build artefak release juga divalidasi pada setiap push ke `main`.
3. Menambahkan opsi `workflow_dispatch` untuk menjalankan validasi build non-publishing dengan label versi yang ditentukan.
4. Memisahkan validasi build dari publikasi release. Langkah `softprops/action-gh-release` hanya berjalan untuk push tag dengan format `v*`; push ke `main` dan workflow dispatch tidak menerbitkan release.
5. Menambahkan upload artefak validasi AMD64, ARM64, dan `SHA256SUMS` ke GitHub Actions dengan masa retensi 14 hari.
6. Memastikan workflow memeriksa version output kedua binary, arsitektur ELF melalui `file`, dan checksum dengan `sha256sum --check`.

### Commit

- Workflow release validation: `41fbee821cbf11e84220812ce4c11a981623f804`.

### Pekerjaan yang masih terbuka

1. Menunggu hasil GitHub Actions untuk commit workflow ini dan memperbaiki setiap kegagalan yang ditemukan.
2. Memeriksa artefak hasil build CI: binary AMD64, binary ARM64, version output, dan checksum.
3. Menambahkan/menjalankan automated installer tests untuk failure path, idempotency, update, uninstall, dan preserve-state.
4. Menjalankan validasi pada disposable Ubuntu/systemd AMD64 dan ARM64.
5. Memvalidasi registrasi pending, approval, penerimaan host telemetry, dan suspend pada Central aktual.
6. Tidak membuat tag atau mempublikasikan release sampai release gates disetujui dan lulus.

### Batasan keputusan

Push ke `main` hanya membangun dan mengunggah artefak CI. Tidak ada GitHub Release yang dibuat oleh perubahan ini. Installer produksi tetap belum boleh dipromosikan sebelum artefak dan pengujian host nyata diverifikasi.


---

## Koreksi append-only — pemisahan permission build dan publish

**Waktu pencatatan:** 2026-12-26 14:48 WIB (UTC+07:00)

Workflow release dipisah menjadi dua job agar validasi rutin pada `main` tidak memperoleh permission untuk membuat GitHub Release:

1. Job `build` hanya memiliki `contents: read`, menjalankan seluruh test/build/checksum, dan mengunggah artefak tervalidasi.
2. Job `publish` hanya berjalan pada push tag `v*`, memiliki `contents: write`, mengunduh artefak dari job build, lalu menerbitkan GitHub Release.
3. Build pada push `main` dan workflow dispatch tetap non-publishing.

**Commit koreksi workflow:** `503bd72b69260bf3fd7f17dd0a444f307f152c4a`.

Hasil CI untuk commit ini masih harus diperiksa. Perubahan ini tidak membuat tag atau GitHub Release.


---

## Entry 2026-12-26 — Verifikasi artefak CI dan smoke test installer

**Status:** Build artefak non-publishing berhasil diverifikasi. Smoke test installer ditambahkan dan menunggu CI terbaru.

**Waktu pencatatan:** 2026-12-26 15:05 WIB (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Hasil verifikasi artefak

GitHub Actions — [Agent Core Release run #4](https://github.com/simfinance/nadi-agent/actions/runs/51917611623)

- Unit tests: success.
- Race tests: success.
- go vet: success.
- Linux AMD64 dan ARM64 build: success.
- Version stamping: success.
- Upload artefak: success.
- Job publish: skipped sesuai desain karena trigger bukan tag release.

Artefak CI diunduh dan diperiksa secara terpisah:
- ZIP berisi binary AMD64, binary ARM64, dan `SHA256SUMS`.
- `sha256sum --check SHA256SUMS`: kedua binary valid.
- `file`: AMD64 terdeteksi sebagai ELF x86-64 dan ARM64 sebagai ELF ARM aarch64.
- Binary AMD64 menghasilkan `NADI Agent 0.0.0-ci.4`.

Tidak ada GitHub Release atau tag yang dibuat.

### Pekerjaan yang diselesaikan pada entry ini

1. Menambahkan `tests/installer-smoke.sh` untuk memeriksa instalasi binary ke direktori test, checksum valid, checksum salah, checksum tanpa asset arsitektur yang diminta, binary yang gagal version check, dan urutan tahapan instalasi.
2. Menambahkan eksekusi smoke test installer ke workflow Go validation.
3. Mempertahankan alur installer sederhana: verifikasi SHA-256 sebelum membuat akun runtime dan direktori konfigurasi/state.
4. Memisahkan job build dan publish agar build rutin hanya memerlukan `contents: read`; job publish hanya aktif untuk tag release.

### Commit

- Release workflow dan pemisahan permission: `503bd72b69260bf3fd7f17dd0a444f307f152c4a`.
- Checkpoint sebelumnya: `02bb4043976e1dc265d0f646d871f03c6e35aa7d`.
- Installer smoke test: `960672979f2b2077100425f4ea9826a761f9c351`.
- Integrasi smoke test ke CI: `21bfad49f09407f7594342a709c361aef43790af`.

### Pekerjaan yang masih terbuka

1. Menunggu CI terbaru untuk smoke test installer dan memperbaiki jika ada kegagalan.
2. Memeriksa hasil artifact upload dari workflow terbaru.
3. Melakukan pengujian pada disposable Ubuntu/systemd AMD64 dan ARM64 untuk fresh install, repeat install, update, uninstall, preserve-state, dan Central unavailable.
4. Memvalidasi enrollment pending, approval, host telemetry, dan suspend terhadap deployment Central aktual.
5. Tidak membuat tag atau memublikasikan release sebelum release gates diselesaikan dan disetujui.

### Batasan keputusan

Tidak menambahkan signing, token, bearer credential, atau mekanisme keamanan tambahan. SHA-256 tetap menjadi pemeriksaan integritas distribusi yang disetujui. Artefak CI bukan release produksi dan tidak boleh dipakai sebagai URL instalasi latest.


---

## Koreksi append-only — format checksum pada installer smoke test

**Waktu pencatatan:** 2026-12-26 15:10 WIB (UTC+07:00)

Run Go validation #899 menemukan ketidaksesuaian pada fixture checksum test, bukan pada installer: mock test menulis path absolut sebagai nama file checksum, sedangkan release `SHA256SUMS` menggunakan nama asset relatif. Fixture diperbaiki agar menghasilkan checksum dengan basename asset yang sama seperti release sebenarnya.

- Commit koreksi: `42e8d5f442e0ac94283f87fed4aa564a5733d3ed`.
- CI untuk commit koreksi harus lulus sebelum smoke test dianggap tervalidasi.


---

## Koreksi append-only — smoke test tanpa hak root

**Waktu pencatatan:** 2026-12-26 15:12 WIB (UTC+07:00)

Run Go validation #901 berhasil menjalankan syntax check tetapi smoke test berhenti karena test mencoba mengubah owner direktori sementara menjadi root pada GitHub-hosted runner non-root. Installer produksi tetap harus mengatur ownership root/non-root; test harness sekarang membungkus perintah `install` agar mengabaikan flag ownership hanya untuk direktori sementara test dan tetap menjalankan binary install/copy yang sebenarnya.

- Commit koreksi: `e9c83a89396cfd167b59204a102956f26e6c705c`.
- Menunggu CI berikutnya; jangan menganggap smoke test lulus sebelum job tersebut success.


---

## Entry 2026-12-27 — Installer lifecycle smoke-test expansion

**Status:** Test coverage expanded and committed. CI for the new test changes is pending; this entry does not claim those new assertions have passed yet.

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Verifikasi baseline sebelum perubahan

- Go validation run [#51920612127](https://github.com/simfinance/nadi-agent/actions/runs/51920612127): **success**.
  - Installer shell syntax and existing installer smoke tests.
  - gofmt, unit tests, race tests, go vet.
  - Linux AMD64 and ARM64 builds.
- Release validation run [#51920612183](https://github.com/simfinance/nadi-agent/actions/runs/51920612183): build **success**, publish **skipped** because this was not a release-tag event.
- Commit terbaru di Central dan Laravel Agent diperiksa sebelum perubahan; tidak ada perubahan pada kedua repository dalam pekerjaan ini.

### Pekerjaan yang diselesaikan

1. Memperluas `tests/installer-smoke.sh` agar menjalankan implementasi asli `install_service` dengan lokasi unit sementara.
2. Memastikan unit systemd yang dihasilkan menetapkan user/group non-root `nadi-agent`, menjalankan `--enroll` sebagai `ExecStartPre`, menjalankan binary utama, memiliki restart delay, dan membatasi writable paths sesuai direktori runtime.
3. Memastikan urutan operasi systemd yang diuji mencakup daemon reload, enable, dan restart.
4. Menambahkan skenario uninstall yang memastikan binary dan unit service dihapus, sedangkan konfigurasi, identity, dan queued telemetry spool tetap dipertahankan.
5. Menjaga test tetap dapat dijalankan pada GitHub-hosted runner non-root dengan mem-mock operasi ownership host-level; operasi pembuatan file, mode, unit service, dan penghapusan tetap diuji.

### Commit

- Perluasan lifecycle smoke test: `f36f21049c5990c7e97fecc3a3e376d6ed010d3b`.
- Isolasi ownership test service agar tidak membutuhkan root: `53703489173f8d20d6ca83718c5eb7758f5bda0a`.

### Pekerjaan yang masih terbuka

1. Menunggu CI pada commit test terbaru dan memperbaiki kegagalan yang benar-benar ditemukan.
2. Menambahkan coverage repeat-install/update dan preserve-config/state ketika direktori telah ada.
3. Menjalankan fresh install, update, uninstall, dan service lifecycle pada disposable Ubuntu/systemd AMD64 serta ARM64.
4. Menjalankan validasi enrollment, approval, telemetry, dan suspend terhadap Central aktual.
5. Tidak membuat release tag atau memublikasikan GitHub Release sebelum seluruh release gates selesai dan disetujui.

### Batasan

Smoke test pada GitHub runner bukan pengganti pengujian systemd host nyata. Tidak ada perubahan pada arsitektur approval, autentikasi, atau protokol telemetry. Tidak ada release yang diterbitkan.


---

## Koreksi append-only — fixture binary pada skenario uninstall

Review manual setelah penambahan skenario uninstall menemukan bahwa fixture perlu membuat ulang direktori binary sementara setelah skenario checksum failure menghapus direktori instalasi. Test sekarang membuat parent directory sebelum menulis binary dummy. Ini hanya koreksi test fixture, tidak mengubah installer.

- Commit koreksi: `d1f4c356b7b13186d5aa4bda4e4dfcc9bc14beb6`.
- CI untuk rangkaian test lifecycle terbaru tetap harus lulus sebelum coverage ini dinyatakan tervalidasi.


---

## Koreksi append-only — pemanggilan real systemd unit writer dalam smoke test

**Waktu pencatatan:** 2026-12-28 (UTC+07:00)

Run Go validation [#908](https://github.com/simfinance/nadi-agent/actions/runs/52027443742) gagal pada assertion file systemd. Log menunjukkan installer smoke test mengganti fungsi `install_service` dengan mock untuk menguji urutan instalasi, lalu tanpa sengaja memanggil mock yang sama ketika bermaksud menguji isi unit systemd sebenarnya. Installer produksi tidak menjadi penyebab kegagalan.

### Koreksi

1. Test sekarang menyimpan definisi asli `install_service` sebagai `install_service_real` sebelum fungsi tersebut diganti oleh mock urutan instalasi.
2. Skenario verifikasi systemd secara eksplisit memanggil `install_service_real`, dengan `SERVICE_FILE` diarahkan ke direktori sementara.
3. Pemeriksaan isi unit, perintah systemctl, dan uninstall/preserve-state tetap dipertahankan. Tidak ada assertion yang dilonggarkan.

**Commit koreksi:** `bf39dd872e0d676efb3c6d1eb186b1975ca6798a`.

### Status

- Release validation run #16: build success; publish skipped karena tidak ada tag release.
- Go validation run #908: failure hanya pada installer smoke test; langkah Go lainnya dilewati oleh workflow setelah kegagalan tersebut.
- CI untuk commit koreksi ini harus lulus sebelum smoke test lifecycle dianggap tervalidasi.

### Pekerjaan berikutnya

1. Verifikasi CI commit koreksi.
2. Tambahkan pengujian repeat-install/update dan preservasi konfigurasi/state dengan direktori yang telah ada.
3. Lanjutkan pengujian host Ubuntu/systemd AMD64 dan ARM64 serta integrasi Central aktual.


---

## Entry 2026-12-28 — Repeat setup dan Central unavailable smoke coverage

**Status:** Test coverage ditambahkan; CI commit perubahan ini masih harus diverifikasi. Belum ada pengujian host Ubuntu/systemd nyata dan belum ada release yang diterbitkan.

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Verifikasi baseline

- Go validation run [#910](https://github.com/simfinance/nadi-agent/actions/runs/52300679255): **success** untuk syntax installer, installer smoke test, gofmt, unit tests, race tests, go vet, Linux AMD64 build, dan Linux ARM64 build.
- Release validation run [#18](https://github.com/simfinance/nadi-agent/actions/runs/52300679251): build **success**; publish **skipped** karena commit bukan push tag release.
- Commit baseline: `e518976e07da9df1bfc3568bf6e04e5d609e4c55`.

### Pekerjaan yang ditambahkan

1. Memperluas installer smoke test untuk menjalankan kembali implementasi asli `prepare_directories` pada direktori konfigurasi dan state yang sudah berisi data.
2. Memastikan konfigurasi Central dan custom setting yang telah ada tidak ditimpa saat direktori disiapkan ulang.
3. Memastikan identity dan queued telemetry spool tetap tersedia setelah persiapan direktori diulang.
4. Menambahkan simulasi kegagalan `systemctl restart` untuk memeriksa bahwa installer tetap menyelesaikan pemasangan unit dan mengeluarkan peringatan ketika service belum dapat dimulai, termasuk saat Central tidak tersedia.
5. Tidak mengubah protokol, mekanisme approval, atau menambah token/signing.

### Commit

- Test coverage repeat setup dan Central outage: `ba1df08d952ccac12165fa7910bba8d8952af105`.

### Pekerjaan yang masih terbuka

1. Menunggu CI untuk test coverage baru dan memperbaiki kegagalan jika ditemukan.
2. Memeriksa apakah skenario update binary dan preservasi state secara end-to-end perlu ditambahkan pada harness tanpa mengklaim sebagai pengganti host nyata.
3. Menjalankan fresh install, repeat install, update, uninstall, dan preserve-state pada disposable Ubuntu/systemd AMD64 serta ARM64.
4. Memvalidasi enrollment pending, approval, telemetry, dan suspend terhadap Central aktual.
5. Tidak membuat tag atau GitHub Release sebelum release gates selesai dan disetujui.

### Batasan

Test ini menggunakan mock systemctl dan filesystem sementara pada GitHub runner. Ini memverifikasi perilaku fungsi installer yang diuji, bukan pengganti validasi systemd host nyata. Tidak ada release tag atau publikasi release.


---

## Koreksi append-only — assertion warning Central unavailable

Review assertion pada test Central unavailable menemukan perbedaan kapitalisasi antara pesan installer `The service could not start immediately` dan pola grep test. Assertion disesuaikan agar mencocokkan pesan aktual; tidak ada perubahan pada installer atau perilaku runtime.

- Commit koreksi test: `9e595a58398380aaed994b5df22ce0e64eeee580`.
- CI untuk commit koreksi dan checkpoint terbaru tetap harus diverifikasi.


---

## Koreksi append-only — isolasi direktori log pada repeat setup test

Go validation run [#52301491475](https://github.com/simfinance/nadi-agent/actions/runs/52301491475) menemukan bahwa skenario repeat setup menjalankan implementasi asli `prepare_directories`, yang membuat `/var/log/nadi` secara langsung. Pada GitHub-hosted runner non-root, operasi tersebut ditolak. Test wrapper kini memetakan direktori log tersebut ke direktori sementara test, sama seperti direktori konfigurasi dan state. Ini masalah isolasi test, bukan kegagalan installer pada host root.

- Commit koreksi: `42a4689e13ee377684108a7f4f1c4f80dac7585e`.
- Menunggu CI terbaru; test coverage belum dinyatakan lulus.


---

## Koreksi append-only — teks lengkap warning restart service

Go validation run [#52301643015](https://github.com/simfinance/nadi-agent/actions/runs/52301643015) berhasil melewati shell syntax, tetapi smoke test gagal karena assertion warning tidak mencocokkan teks lengkap yang dicetak installer. Pesan aktual diawali `The service...`; pola assertion diperbarui untuk mencocokkan frasa tersebut. Simulasi restart failure telah mencapai jalur yang diuji; kegagalan run ini berasal dari assertion teks.

- Commit koreksi: `12c381a2095e2eb9f375fcae12cbb494dc42088a`.
- CI ulang masih harus lulus sebelum test dinyatakan valid.


---

## Entry 2026-12-28 — Binary update dan preservasi runtime state

**Status:** Test update binary ditambahkan; CI untuk commit ini belum diverifikasi. Tidak ada perubahan pada installer produksi dan tidak ada release yang diterbitkan.

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Verifikasi baseline

- Go validation run [#52301770744](https://github.com/simfinance/nadi-agent/actions/runs/52301770744): **success** untuk shell syntax, installer smoke test, gofmt, unit tests, race tests, go vet, serta Linux AMD64/ARM64 build.
- Release validation run untuk commit baseline masih pending saat pekerjaan dilanjutkan.
- Central dan Laravel Agent tidak memiliki commit baru sejak baseline yang diverifikasi; CI terakhir keduanya success.

### Pekerjaan yang ditambahkan

1. Mempertahankan definisi asli `download_release` sebelum fungsi diganti mock untuk pengujian urutan instalasi.
2. Menambahkan fixture binary dengan versi yang dapat diubah agar test dapat membedakan binary lama dan binary hasil update.
3. Menjalankan implementasi asli `download_release` terhadap binary lama yang sudah terpasang.
4. Memverifikasi binary hasil update menggantikan versi sebelumnya dan file sementara `.new` tidak tertinggal.
5. Memverifikasi konfigurasi Central, custom setting, identity, dan queued telemetry spool tetap sama setelah update binary.
6. Test menggunakan direktori sementara dan mock download; belum menggantikan pengujian update pada host Ubuntu/systemd nyata.

### Commit

- Binary update/preserve-state smoke test: `a55ddb6c24b6386aabf973f14c2cdc183ce427ba`.

### Pekerjaan yang masih terbuka

1. Menunggu dan menindaklanjuti Go validation serta release build validation untuk perubahan ini.
2. Menjalankan install/update/uninstall dan service lifecycle pada disposable Ubuntu/systemd AMD64 dan ARM64.
3. Memvalidasi enrollment pending, approval, telemetry, dan suspend terhadap Central aktual.
4. Tidak membuat tag atau GitHub Release sebelum seluruh release gates selesai dan disetujui.

### Batasan

Perubahan hanya memperluas test harness. Installer produksi tidak diubah. Test ini memverifikasi atomic binary replacement dan preservasi file pada filesystem sementara, bukan kepemilikan, permission, atau systemd lifecycle host nyata.


---

## Koreksi append-only — menyimpan downloader asli sebelum mock

Go validation run [#52302173688](https://github.com/simfinance/nadi-agent/actions/runs/52302173688) gagal pada assertion versi binary setelah skenario update. Pemeriksaan log dan urutan deklarasi test menunjukkan bahwa fungsi `download_release_real` tersalin setelah `download_release` diganti mock urutan instalasi. Akibatnya test memanggil mock, bukan implementasi downloader asli. Test diperbaiki dengan menyimpan fungsi asli sebelum deklarasi mock.

- Commit koreksi: `a187dc487b4f2ecdae3e476d41b36e770e5c5a5f`.
- Installer produksi tidak berubah.
- CI koreksi harus lulus sebelum binary update/preserve-state smoke test dinyatakan valid.


---

## Entry 2026-12-29 — Binary update smoke test dan release build validation lulus

**Status:** Automated validation pada commit checkpoint sebelumnya lulus. Perubahan ini masih belum membuktikan instalasi pada host Ubuntu/systemd nyata atau integrasi Central produksi.

**Waktu pencatatan:** 2026-12-29 10:02 WIB (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Verifikasi

Commit yang diuji: `39295aae72f6d52421b795ca42d44566991b354a`.

1. Go validation run [#52302301321](https://github.com/simfinance/nadi-agent/actions/runs/52302301321): **success**.
   - Installer shell syntax: success.
   - Installer smoke tests: success, termasuk update binary melalui implementasi downloader asli dan pemeriksaan preservasi konfigurasi/identity/spool.
   - gofmt: success.
   - Unit tests: success.
   - Race tests: success.
   - go vet: success.
   - Linux AMD64 build: success.
   - Linux ARM64 build: success.
2. Release build validation run [#52302301074](https://github.com/simfinance/nadi-agent/actions/runs/52302301074): build **success**.
   - Version validation, installer syntax, unit tests, race tests, go vet, AMD64/ARM64 build, dan upload validation artifacts: success.
   - Job publish: **skipped** sesuai desain karena tidak dipicu oleh tag release.
3. Koreksi sebelumnya pada test harness terbukti efektif: fungsi downloader asli disimpan sebelum mock urutan instalasi dipasang. Skenario update kini benar-benar memanggil downloader asli dengan mock transport/asset.

### Commit terkait

- Test binary update: `a55ddb6c24b6386aabf973f14c2cdc183ce427ba`.
- Koreksi urutan penyimpanan downloader asli: `a187dc487b4f2ecdae3e476d41b36e770e5c5a5f`.
- Checkpoint sebelum entry ini: `39295aae72f6d52421b795ca42d44566991b354a`.

### Pekerjaan yang masih terbuka

1. Menjalankan fresh install, repeat install, update, uninstall, dan preserve-state pada disposable Ubuntu/systemd AMD64 serta ARM64. GitHub runner smoke test bukan pengganti host nyata.
2. Memvalidasi alur Central aktual: enrollment pending, admin approval, Control Poll, host telemetry diterima setelah approval, serta telemetry ditolak setelah suspend.
3. Memeriksa hasil validasi artefak release dan mempertahankan pemisahan build non-publishing dengan publish khusus tag.
4. Tidak membuat tag atau GitHub Release tanpa persetujuan eksplisit.

### Batasan

Belum ada release tag atau binary produksi yang diterbitkan. Agent Core belum boleh dinyatakan siap dipasang pada host pengguna sampai pengujian host nyata dan integrasi Central selesai.


---

## Entry 2026-12-29 — Checkpoint CI dan artefak AMD64/ARM64 diverifikasi

**Status:** Checkpoint commit dan release build validation lulus. Tidak ada release tag atau publikasi GitHub Release.

**Waktu pencatatan:** 2026-12-29 10:05 WIB (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Hasil CI untuk checkpoint

Checkpoint commit: `a09fb56d7e0ab9a5537c715f194c281080901591`.

1. Go validation [run #52437867254](https://github.com/simfinance/nadi-agent/actions/runs/52437867254): **success**.
   - Installer shell syntax dan installer smoke tests: success.
   - gofmt, unit tests, race tests, go vet: success.
   - Linux AMD64 dan ARM64 builds: success.
2. Release build validation [run #52437867245](https://github.com/simfinance/nadi-agent/actions/runs/52437867245): build **success**.
   - Version validation, installer shell syntax, unit tests, race tests, go vet, AMD64/ARM64 build, dan artifact upload: success.
   - Job publish: **skipped** karena event adalah push ke `main`, bukan tag release.

### Pemeriksaan artefak CI

Artefak dari release validation run [#52302301074](https://github.com/simfinance/nadi-agent/actions/runs/52302301074), artifact `nadi-agent-0.0.0-ci.30-linux`, diunduh dan diperiksa langsung:

- ZIP berisi `nadi-agent-linux-amd64`, `nadi-agent-linux-arm64`, dan `SHA256SUMS`.
- `sha256sum --check SHA256SUMS`: kedua binary **OK**.
- `file`: AMD64 terdeteksi ELF x86-64; ARM64 terdeteksi ELF ARM aarch64.
- Binary AMD64 dapat dijalankan dan mengembalikan `NADI Agent 0.0.0-ci.30`.
- Eksekusi binary ARM64 tidak dilakukan pada host x86-64; arsitektur ELF dan checksum telah diverifikasi.

Artefak ini merupakan artefak validasi CI, bukan GitHub Release produksi.

### Pekerjaan yang masih terbuka

1. Pengujian host nyata pada disposable Ubuntu/systemd AMD64 dan ARM64: fresh install, repeat install, update, service lifecycle, uninstall, dan preservasi state.
2. Pengujian integrasi dengan Central aktual: enrollment pending, approval admin, Control Poll, penerimaan host telemetry, dan penghentian telemetry setelah suspend.
3. Publikasi release hanya setelah seluruh release gate di atas selesai dan ada persetujuan eksplisit.
4. Pemeriksaan lintas repository tetap menunjukkan Central pada commit `793c2c7f9e77483635de38b84c9361253e0098f2` dengan CI success [#51228686104](https://github.com/simfinance/nadi-central/actions/runs/51228686104), serta Laravel Agent pada commit `92d9143508c1210544226c4326d8016998b79213` dengan CI success [#50805731121](https://github.com/simfinance/nadi-laravel-agent/actions/runs/50805731121).

### Batasan

Validasi CI, checksum, format binary, dan eksekusi AMD64 telah diperiksa. Hal-hal tersebut tidak membuktikan service systemd berjalan pada host Ubuntu nyata atau telemetry diterima Central aktual. Agent Core belum dinyatakan production-ready; tidak ada tag/release yang dibuat.


---

## Entry 2026-12-29 — Ubuntu systemd lifecycle AMD64/ARM64 dan kesiapan aktivasi Central

**Status:** Disposable Ubuntu/systemd lifecycle validation lulus untuk AMD64 dan ARM64. Central lifecycle/approval test lulus di CI. Live production Central integration dan publikasi release masih terbuka.

**Waktu pencatatan:** 2026-12-29 (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Perubahan dan temuan installer

1. Menambahkan `tests/installer-host-smoke.sh` dan workflow `.github/workflows/installer-host.yml` yang menjalankan pengujian pada runner Ubuntu 24.04 systemd AMD64 dan ARM64.
2. Pengujian menjalankan installer sungguhan pada host disposable, bukan hanya memanggil fungsi dengan systemctl mock.
3. Skenario host mencakup fresh install, service startup, update binary, preservasi konfigurasi/identity/spool, simulasi enrollment gagal saat Central tidak tersedia, pemulihan setelah enrollment kembali tersedia, dan uninstall yang tetap mempertahankan data.
4. Pengujian pertama menemukan bug cleanup trap pada `download_release`: RETURN trap masih aktif setelah fungsi kembali dan mencoba mengakses variabel lokal yang sudah tidak tersedia ketika fungsi pemanggil selesai.
5. Installer diperbaiki agar RETURN trap membersihkan direktori sementara dan menghapus trap setelah pemanggilan pertama. Perbaikan diuji ulang pada kedua arsitektur.
6. Test fixture checksum diperbaiki agar memilih asset sesuai arsitektur runner (AMD64 atau ARM64).
7. Failure marker untuk simulasi Central outage dipindahkan ke state directory yang terlihat oleh systemd service meskipun unit memakai `PrivateTmp=true`.
8. README dan installation contract diperbarui dengan prosedur aktivasi admin Central serta status validasi terbaru. Kontrak Central juga dikoreksi: host telemetry memerlukan Agent Core installed+approved, bukan approval Laravel application.

### Commit Agent Core terkait

- Workflow host lifecycle: `add292d7d15873654ff1af1cb48b0463f418c6e7`.
- Perbaikan cleanup trap installer: `5c01f845b816da5e37d6c36c860f4dec6db6a73a`.
- Fixture checksum AMD64/ARM64: `3b4c02cb01e3b2e249a11e0e1d909194852f5742`.
- Assertion outage berdasarkan service state: `71d849c525593d8a43b128688d0053d00524fd82`.
- Marker outage yang terlihat oleh service: `7c91cd513e2fad14fc15f2ca34d6ae5b14472b87`.
- Koreksi urutan deklarasi state path: `1a01d63ea7586d68ef05fc4ad5425654e51104a9`.
- Koreksi kontrak approval Central: `a67ac4e754f081723bed600326ab509dc981ea3d`.
- Dokumentasi install dan aktivasi Central: `eb302692717a00273c109688a775c2d83d91ce09`, `7c90b09d756973dd0982582c9d9f31a0eec04bb2`.

### Verifikasi Agent Core

1. Ubuntu/systemd host validation [run #52443636513](https://github.com/simfinance/nadi-agent/actions/runs/52443636513): **success** pada AMD64 dan ARM64.
2. Host validation terbaru setelah dokumentasi diperbarui [run #52444173626](https://github.com/simfinance/nadi-agent/actions/runs/52444173626): **success** pada AMD64 dan ARM64.
3. Go validation [run #52443636553](https://github.com/simfinance/nadi-agent/actions/runs/52443636553): **success** — shell syntax, installer smoke, gofmt, unit tests, race tests, go vet, Linux AMD64 dan ARM64 build.
4. Release build validation [run #52443636532](https://github.com/simfinance/nadi-agent/actions/runs/52443636532): build **success**, upload artifact **success**, publish **skipped** karena bukan tag release.
5. Go validation untuk commit dokumentasi terbaru `7c90b09d756973dd0982582c9d9f31a0eec04bb2` sedang berjalan pada [run #52444173606](https://github.com/simfinance/nadi-agent/actions/runs/52444173606); release validation untuk commit yang sama menunggu antrean pada [run #52444173649](https://github.com/simfinance/nadi-agent/actions/runs/52444173649).

### Perubahan dan verifikasi Central

1. Memperluas `AgentCoreApprovalTelemetryLifecycleTest` untuk mengirim `server_metrics` dan `nginx_metrics` dalam satu batch Agent Core-only.
2. Memastikan host telemetry diterima setelah approval dan tetap ditolak setelah suspend.
3. Memastikan Agent Core-only dengan `applications_count=0` muncul pada daftar **Management → Agent Core Approval**, sehingga administrator dapat menyetujui host producer tanpa Laravel application.
4. Central CI [run #52444065593](https://github.com/simfinance/nadi-central/actions/runs/52444065593): **success** untuk PHP tests, Agent Core approval/list visibility, telemetry backend integration, dan Prometheus scrape.
5. Commit test Central: `d682b2131718e1b1ba9fba541ed01310080174d8`, `b9f735184d4c5c1b86eb17d5e60b36146dda715e`, `dd64d22984f15c4167facdbccd2ac0f8de8d9286`.
6. Checkpoint Central diperbarui secara append-only; commit terakhirnya `59a18400968a5410232a7a9d04c576aaeaa77c45`.

### Prosedur aktivasi yang didokumentasikan

- Administrator Central membuka `/management/agent-approvals`.
- Agent Core-only tampil dengan jumlah aplikasi 0.
- Admin memilih Approve; persetujuan ini hanya membuka host telemetry Agent Core.
- Agent menerima status approved melalui Control Poll dan mulai mengirim host telemetry.
- Suspend/Reactivate mengendalikan host scope; Laravel application approval tetap independen.

### Release gates yang masih terbuka

1. Validasi enrollment, Control Poll, host telemetry persistence, dan suspend terhadap deployment Central produksi yang sebenarnya. CI Central dan simulasi outage bukan pengganti koneksi produksi.
2. Memublikasikan release kompatibel dengan asset AMD64, ARM64, dan `SHA256SUMS`. Belum ada tag/release yang dibuat.
3. Setelah release dan live Central integration tervalidasi, jalur instalasi pelanggan baru dapat dinyatakan production-ready.

### Batasan dan keputusan

- Pengujian systemd pada Ubuntu 24.04 AMD64 dan ARM64 telah lulus, menggunakan test binary dan Central outage simulation.
- Central lifecycle dan approval admin telah lulus dalam database/HTTP test CI Central.
- Belum ada pendaftaran Agent Core percobaan pada Central produksi; tidak membuat record uji atau mengubah status server produksi tanpa persetujuan.
- Tidak ada signing, bearer token, atau mekanisme keamanan tambahan yang ditambahkan.
- Tidak ada tag atau GitHub Release yang diterbitkan.


---

## Koreksi append-only — validasi dokumentasi dan checkpoint terbaru

**Waktu pencatatan:** 2026-12-29 (UTC+07:00)

Setelah pembaruan README dan installation contract yang menjelaskan prosedur aktivasi Central serta sisa production gate, validasi ulang pada commit dokumentasi `6f85f319eba195f2560259bb0bf6f9dd7d1d6e75` memberikan hasil:

1. Go validation [run #52444367678](https://github.com/simfinance/nadi-agent/actions/runs/52444367678): **success** untuk shell syntax, installer smoke, gofmt, unit tests, race tests, go vet, Linux AMD64 build, dan Linux ARM64 build.
2. Ubuntu/systemd host lifecycle [run #52444367605](https://github.com/simfinance/nadi-agent/actions/runs/52444367605): **success** pada AMD64 dan ARM64.
3. Release build validation [run #52444367569](https://github.com/simfinance/nadi-agent/actions/runs/52444367569): build dan artifact upload **success**; job publish **skipped** karena tidak ada tag release.
4. Central checkpoint commit `59a18400968a5410232a7a9d04c576aaeaa77c45` juga memiliki CI **success** pada [run #52444244134](https://github.com/simfinance/nadi-central/actions/runs/52444244134).

README dan installation contract kini secara eksplisit menyatakan bahwa pengujian Ubuntu/systemd disposable sudah lulus, tetapi command instalasi pelanggan belum production-ready sampai release kompatibel dipublikasikan dan live Central enrollment/approval/telemetry tervalidasi.

Tidak ada perubahan pada protokol, tidak ada release tag, dan tidak ada GitHub Release yang diterbitkan.


---

## Entry 2026-12-29 — Live Central trial target ditetapkan dan installer release pin disiapkan

**Status:** Trial target telah ditetapkan. Installer mendukung pemilihan release candidate secara eksplisit. Automated checks untuk perubahan installer lulus. Live Central preflight/enrollment belum dijalankan.

**Waktu pencatatan:** 2026-12-29 (UTC+07:00)

**Repository:** `simfinance/nadi-agent`  
**Branch:** `main`

### Trial target

- Central aktual yang disetujui untuk trial: `https://nadi.pesantrenalirsyad.org`.
- URL ini sudah sama dengan default `NADI_CENTRAL_URL` pada installer.
- Enrollment, Control Poll, dan telemetry akan memakai API Central:
  - `POST /api/v1/nadi/agent/enroll`
  - `POST /api/v1/nadi/agent/control/poll`
  - `POST /api/v1/nadi/agent/telemetry/batches`
- Trial tetap Agent Core-only: tidak mengirim Laravel application manifest dan tidak mengubah approval aplikasi.
- Prosedur lengkap ada di `docs/LIVE-CENTRAL-TRIAL.md`.

### Temuan kompatibilitas release

1. GitHub releases API menunjukkan prerelease terbaru saat pemeriksaan adalah `v0.7.6-rc.4`.
2. Tag tersebut menunjuk ke commit `ed33fbb187774892770e54fe53155c5a8ac37b97`, yang README-nya masih mendeskripsikan arsitektur lama: enrollment token, Agent/per-application credentials, Ed25519 Activation Grant, dan helper provisioning.
3. Release tersebut tidak boleh dipasang dengan current host-only Agent Core installer walaupun nama dua binary cocok.
4. Central `GET /api/v1/nadi/releases/manifest` masih menyebut `0.7.6-rc.3`, sehingga manifest itu stale terhadap prerelease lama `v0.7.6-rc.4`. Manifest perlu disinkronkan saat trial release kompatibel disiapkan.
5. Tidak ada tag atau GitHub Release baru yang dibuat.

### Perubahan installer

- Installer sekarang menerima `NADI_AGENT_VERSION` opsional untuk mengunci download ke tag yang dipilih, termasuk prerelease.
- Jika variabel tidak diisi, installer tetap memakai GitHub latest stable release.
- Format versi divalidasi sebelum URL release dibentuk; ini mencegah URL path arbitrary.
- Installer smoke test mencakup default latest-stable URL dan explicit prerelease URL.
- Contoh trial command (hanya setelah compatible prerelease diterbitkan):
  `curl -fsSL https://raw.githubusercontent.com/simfinance/nadi-agent/main/install.sh | sudo env NADI_AGENT_VERSION=vX.Y.Z-rc.1 bash`.

### Commit terkait

- Explicit release version support: `fb10783da16547d66fa43c0934f9dc5fafc41f71`.
- Smoke test untuk pinned release: `d09f080f3ed4c4c4c2c5c61936a674b62827a2ea`.
- Perbaikan regex validasi versi: `2637797ea59fe6173b2bb0b299f1093cf45238af`.
- Live Central trial runbook: `c238588e72db3287fca57d086b1bfc4c68672e72`.
- Link README ke runbook: `ea3ae0975ae8edec5f8671bcdfd20cade27fe846`.
- Dokumentasi versi pin: `94329ceab0db4e80299c5604c469b22b92ab3ad0`.

### Verifikasi

1. Ubuntu/systemd lifecycle untuk AMD64 dan ARM64 pada commit `2637797ea59fe6173b2bb0b299f1093cf45238af`: [run #52465633170](https://github.com/simfinance/nadi-agent/actions/runs/52465633170) **success**.
2. Go validation pada commit yang sama: [run #52465633327](https://github.com/simfinance/nadi-agent/actions/runs/52465633327) **success** — shell syntax, installer smoke termasuk version pin, gofmt, unit tests, race tests, go vet, AMD64 dan ARM64 builds.
3. Release build validation [run #52465633150](https://github.com/simfinance/nadi-agent/actions/runs/52465633150) sedang berjalan ketika entry ini ditulis; belum ada publish job/tag.
4. Central domain belum bisa diperiksa dari execution environment ini: DNS lookup `nadi.pesantrenalirsyad.org` gagal dari container/tool runtime. Ini tidak membuktikan Central down; preflight harus dijalankan dari server trial atau jaringan pengguna.

### Gerbang trial yang masih terbuka

1. Menjalankan read-only preflight dari host trial: DNS, HTTPS/TLS, Central manifest, Ubuntu/systemd, dan arsitektur.
2. Memastikan release candidate kompatibel dibuat dari current `main`, lalu menerbitkan tag/release trial setelah persetujuan eksplisit.
3. Menyinkronkan Central release manifest ke versi trial yang benar.
4. Install pada host Ubuntu disposable yang disetujui, lihat pending di halaman admin, approve, verifikasi `server_metrics` dan `nginx_metrics`, suspend, reactivate, dan cleanup.
5. Memastikan tidak ada Laravel app yang didaftarkan/diubah dalam trial Agent Core.

### Batasan

Belum ada koneksi live, enrollment, approval, telemetry write, suspend/reactivate, atau perubahan data Central aktual. Belum ada trial binary release yang diterbitkan.


---

## Koreksi append-only — Central trial target, release pin, dan preflight jaringan

**Waktu pencatatan:** 2026-12-29 (UTC+07:00)

### Target Central dan temuan release

- Central trial yang disetujui: `https://nadi.pesantrenalirsyad.org`.
- URL tersebut cocok dengan default Central URL pada Agent Core installer.
- Published prerelease terbaru yang ditemukan adalah `v0.7.6-rc.4`; tag menunjuk pada commit lama `ed33fbb187774892770e54fe53155c5a8ac37b97` yang masih menggunakan credential/Activation Grant/provisioning architecture terdahulu. Release tersebut tidak boleh dipasang dengan Agent Core host-only saat ini.
- Central release manifest di source saat ini masih menyebut `0.7.6-rc.3`; harus disinkronkan ketika compatible trial release dibuat.

### Perubahan yang dikerjakan

1. Installer menerima `NADI_AGENT_VERSION` opsional untuk mengambil asset dari tag release yang dipilih secara eksplisit, termasuk prerelease. Tanpa variabel tersebut installer memakai GitHub latest stable.
2. Format tag divalidasi sebelum URL release dibentuk.
3. Default development version Agent diubah dari nilai release lama ke `0.8.0-dev`; build release tetap di-stamp dari tag melalui workflow.
4. Ditambahkan `docs/LIVE-CENTRAL-TRIAL.md` dengan langkah trial, acceptance criteria, cleanup, dan batasan.
5. Ditambahkan `tests/central-preflight.sh` serta workflow manual-only `.github/workflows/central-preflight.yml` untuk GET release manifest melalui HTTPS tanpa enrollment atau penulisan data.
6. Central preflight workflow dibuat manual-only agar tidak menguji endpoint eksternal pada setiap commit.

### Commit terkait

- Release version pin support: `fb10783da16547d66fa43c0934f9dc5fafc41f71`.
- Pinned release smoke coverage: `d09f080f3ed4c4c4c2c5c61936a674b62827a2ea`.
- Regex validation correction: `2637797ea59fe6173b2bb0b299f1093cf45238af`.
- Trial runbook: `c238588e72db3287fca57d086b1bfc4c68672e72`.
- Read-only preflight script/workflow: `401a4c683e916caebf33a3ef1c7eacd3f1ed9bfe`, `bff03be4d707091895ba5bd0543c357a3d8441e3`.
- Manual-only workflow: `33ea27e04bc3416c411e0aef153f8150788e6bbb`.
- Development version default: `7edfb832885bb1e80778a4cc663bcae90768e1a1`.

### Verifikasi dan batas jaringan

1. Ubuntu/systemd lifecycle AMD64 dan ARM64 pada source terbaru saat ini [run #52466308884](https://github.com/simfinance/nadi-agent/actions/runs/52466308884): **success**.
2. Go validation untuk source sebelum perubahan development-version terakhir telah melewati shell syntax, installer smoke (termasuk explicit prerelease URL), gofmt, dan unit tests; run #52466105189 kemudian dibatalkan ketika commit lebih baru masuk. Validasi lengkap untuk commit terbaru sedang berjalan pada [run #52466308938](https://github.com/simfinance/nadi-agent/actions/runs/52466308938).
3. Release build validation untuk commit terbaru menunggu antrean pada [run #52466308940](https://github.com/simfinance/nadi-agent/actions/runs/52466308940).
4. Read-only live Central preflight [run #52465947825](https://github.com/simfinance/nadi-agent/actions/runs/52465947825) gagal karena GitHub-hosted runner timeout membuka HTTPS connection (10 detik). Preflight sebelumnya pada [run #52466068790](https://github.com/simfinance/nadi-agent/actions/runs/52466068790) juga gagal. Container development juga gagal DNS lookup. Ini bukan bukti bahwa Central down; jaringan dari host trial harus diuji langsung.
5. Tidak ada live enrollment, approval, telemetry write, suspend/reactivate, tag, atau GitHub Release yang dilakukan.

### Gerbang berikutnya

1. Jalankan read-only preflight dari host trial yang sebenarnya untuk memeriksa DNS, routing, TLS, manifest, Ubuntu/systemd, dan arsitektur.
2. Setelah jaringan terkonfirmasi, siapkan compatible trial prerelease dari current `main` dengan asset AMD64, ARM64, dan `SHA256SUMS`. Penerbitan tag/release tetap menunggu persetujuan eksplisit.
3. Sinkronkan Central release manifest ke versi trial yang benar.
4. Install pada host trial yang disetujui, lalu verifikasi pending → admin approve → host telemetry → suspend → reactivate.
