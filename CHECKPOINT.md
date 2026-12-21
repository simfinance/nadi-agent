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
