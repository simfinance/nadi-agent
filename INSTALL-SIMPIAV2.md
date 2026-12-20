> **Deprecated host-specific installer.** This simpiav2 binary/state installer is not the supported customer installation path. Do not use its commands, state layout, Activation Grant keys, or checksum instructions. Use Composer + `php artisan nadi:install` and see [Approval-Only Runtime Contract](docs/APPROVAL-ONLY-RUNTIME-CONTRACT.md).\n\n# Instalasi NADI Agent v0.7.5-dev — simpiav2

Paket ini disiapkan untuk simpiav2 Linux Ubuntu x86_64. Installer hanya memasang binary dan unit systemd; installer **tidak** melakukan enrollment ulang, membuat Activation Grant, mengubah NADI Central, mengubah Nginx, atau memulai service secara otomatis.

## Prasyarat

- Server `simpiav2` menggunakan `x86_64`.
- Agent sudah terdaftar di Central dan status monitoring aplikasi `ACTIVE`.
- State Agent hasil enrollment tersedia di `/var/lib/nadi/state/state.json` dan dimiliki `nadi-agent:nadi-agent` dengan mode `0600`.
- Public key Activation Central tersedia di `/etc/nadi/keys/activation-public.pem` (Ed25519 PEM yang sudah digunakan sebelumnya).
- Jangan menghapus, mengganti, atau menyalin `state.json` dari server lain. File tersebut berisi credential.
- Tidak boleh ada direktori instalasi legacy `/var/lib/nadi-agent` atau `/etc/nadi-agent`. Installer menolak kondisi tersebut dan tidak memindahkan state/credential secara otomatis.
- Akun sistem `nadi-agent` harus menggunakan home `/var/lib/nadi/state`; installer tidak mengubah home atau membership akun existing secara otomatis.

## 1. Verifikasi paket di server

Ekstrak ZIP ke direktori kerja, lalu:

```bash
uname -m
sha256sum -c BINARIES-SHA256SUMS.txt
./bin/linux-amd64/nadi-agent --version
```

Hasil arsitektur yang diharapkan `x86_64` dan versi `NADI Agent 0.7.5-dev`.

## 2. Jalankan installer

Dari direktori hasil ekstraksi:

```bash
sudo ./scripts/install-simpiav2.sh
```

Installer akan membuat/memastikan user `nadi-agent`, direktori standar kanonis, memasang binary, menyiapkan file environment jika belum ada, memasang unit systemd, dan menjalankan `systemctl daemon-reload`. Binary lama akan dicadangkan dengan timestamp. Existing `state.json` tidak disentuh.

Installer menggunakan layout ADR-0001: binary di `/opt/nadi/bin/`, konfigurasi di `/etc/nadi/`, state di `/var/lib/nadi/state/`, spool di `/var/lib/nadi/spool/`, engine di `/var/lib/nadi/engines/`, log di `/var/log/nadi/`, dan runtime socket di `/run/nadi/`. Installer sengaja **tidak** menjalankan atau mengaktifkan service.

Jika direktori legacy `/var/lib/nadi-agent` atau `/etc/nadi-agent` masih ada, installer berhenti sebelum melakukan perubahan. Installer juga menolak artefak state lama di root `/var/lib/nadi`, termasuk `state.json`, `state-integrity-private.pem`, `agent.lock`, `log-dedupe`, `nginx-error-log-cursor.json`, dan `telemetry-delivery`. Agent Core memiliki guard yang sama agar tidak membuat identity/state baru ketika artefak lama terdeteksi. Jangan menghapus atau memindahkan data tersebut secara manual. Prosedur migrasi/recovery harus menjaga state, integrity key, credential, spool, ownership, permission, dan identitas Agent; prosedur rinci tersebut belum ditetapkan dalam spesifikasi.

## 3. Preflight state dan permission

Jalankan:

```bash
sudo stat -c '%a %U:%G %n' \
    /var/lib/nadi \
    /var/lib/nadi/state/state.json \
    /etc/nadi/keys/activation-public.pem \
    /opt/nadi/bin/nadi-agent
```

Ekspektasi:

- `/var/lib/nadi`: `700 nadi-agent:nadi-agent`
- `/var/lib/nadi/state`: `700 nadi-agent:nadi-agent`
- `/var/lib/nadi/spool`: `700 nadi-agent:nadi-agent`
- `/var/lib/nadi/engines`: `700 nadi-agent:nadi-agent`
- `/etc/nadi` dan `/etc/nadi/keys`: `750 root:nadi-agent`
- `/etc/nadi/agent.env`: `640 root:nadi-agent`
- `state.json`: `600 nadi-agent:nadi-agent`
- Activation public key: `644 root:root`
- Binary: `755 root:root`

Jangan menjalankan `cat` atau `jq` terhadap `state.json`; jangan menyalin atau mengirimkan isinya karena memuat credential.

Jika `state.json` belum ada, **jangan start service**. Jangan melakukan enrollment ulang otomatis; periksa status registrasi dan state dengan prosedur operasional NADI terlebih dahulu.

## 4. Aktifkan service setelah preflight

```bash
sudo systemctl enable --now nadi-agent
sudo systemctl status nadi-agent --no-pager
sudo journalctl -u nadi-agent -n 100 --no-pager
```

Control Poll tetap berjalan terpisah dari Activation Gate. Collector dan pengiriman telemetry hanya boleh berjalan ketika grant yang valid mengizinkan scope terkait.

## 5. Pemeriksaan setelah start

```bash
/opt/nadi/bin/nadi-agent --version
sudo systemctl is-active nadi-agent
sudo journalctl -u nadi-agent --since '10 minutes ago' --no-pager
```

Jangan menganggap telemetry sudah tersimpan di Central hanya karena service aktif atau log menyatakan request terkirim. Konfirmasi penerimaan dan penyimpanan perlu dilakukan melalui bukti ACK/record Central.

## 6. Rollback binary

Hentikan service, lalu gunakan backup binary yang dibuat installer. Jangan restore atau mengganti `state.json` untuk rollback binary.

```bash
sudo systemctl stop nadi-agent
ls -1t /opt/nadi/bin/nadi-agent.before-0.7.5-dev.*
```

Pilih backup yang benar setelah memeriksa versinya. Jangan mengembalikan state lama karena dapat mengembalikan credential yang sudah tidak aktif.

## Batasan build

Build ini menyediakan jalur batch JSON untuk record `server_metrics` dan `application_metrics` yang sudah ada di spool. Stream Nginx khusus, HTTP request/error events, redaction HTTP event, penanganan quarantine lengkap untuk seluruh status HTTP, serta pemecahan batch 413 belum dinyatakan selesai. Build ini belum melewati E2E terhadap Central sungguhan; karena itu statusnya development/pilot, bukan production-ready.
