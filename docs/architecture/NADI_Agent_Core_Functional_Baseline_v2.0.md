# NADI Agent Core — Functional Baseline v2.0

**Spesifikasi Teknis Penguncian Empat Fungsi Inti**  
Versi 2.0 | 16 Desember 2026  
Status: Baseline ruang lingkup yang ditetapkan pemilik proyek

> Dokumen ini mengunci ruang lingkup Agent. Dokumen ini tidak menyatakan bahwa seluruh implementasi atau integrasi Central telah selesai dan terverifikasi.

## Kontrol dan status keputusan

Dokumen ini menetapkan bahwa NADI Agent hanya memiliki empat tanggung jawab fungsional inti. Agent dibangun menggunakan Go dan berfokus pada pengumpulan telemetry NGINX, Network, Ubuntu, serta pengiriman seluruh telemetry yang valid ke NADI Central.

| Label | Arti dalam dokumen |
| --- | --- |
| DIKUNCI | Ketetapan ruang lingkup yang wajib dipenuhi implementasi Agent. |
| WAJIB | Persyaratan normatif; implementasi tidak boleh mengabaikannya. |
| TERBUKA | Detail yang memerlukan kontrak teknis atau verifikasi; tidak boleh ditebak. |
| TERVERIFIKASI | Hanya digunakan setelah ada hasil uji aktual yang dapat diperiksa. |

## 1. Tujuan

Menyediakan satu Agent Linux berbasis Go yang mengumpulkan metrics dan logs dari tiga domain sumber (NGINX, Network, dan Ubuntu), memvalidasi kualitas serta provenance data, kemudian mengirimkan seluruh data yang memenuhi syarat ke NADI Central.

Keberhasilan Agent diukur dari ketepatan sumber, validitas nilai, keterlacakan waktu dan identitas, ketahanan terhadap gangguan, serta keberhasilan penerimaan data oleh Central. Banyaknya fitur bukan ukuran keberhasilan.

## 2. Ruang lingkup yang dikunci

| No. | Fungsi inti | Hasil wajib |
| --- | --- | --- |
| 1 | Pengumpulan matriks metrics dan logs NGINX | Metrics NGINX dan log NGINX yang dapat dibaca, diidentifikasi sumbernya, divalidasi, dan diberi timestamp. |
| 2 | Pengumpulan matriks metrics dan logs Network | Metrics interface/jaringan dan log peristiwa jaringan yang tersedia dari sumber OS. |
| 3 | Pengumpulan matriks metrics dan logs Ubuntu | Metrics resource/OS dan log sistem/kernel/service yang diizinkan. |
| 4 | Pengiriman seluruh matriks/log yang tersedia ke Central | Telemetry valid dikemas, diantrekan secara aman, dikirim melalui HTTPS, dan hanya dianggap terkirim setelah ACK sesuai kontrak Central. |

Istilah “matriks log” dalam dokumen ini mencakup dua kelas data yang berbeda: (a) metrics numerik/time-series dan (b) log/event berbasis pesan. Keduanya harus memiliki schema dan jalur ingestion yang dapat dibedakan.

## 3. Fungsi yang bukan tanggung jawab Agent

Selain empat fungsi pada Bagian 2, Agent tidak boleh menambahkan tanggung jawab inti lain tanpa revisi dokumen ini.

- Monitoring aplikasi Laravel, Laravel Bridge, endpoint aplikasi, dan business logic.
- Database monitoring atau database probing.
- Queue dan scheduler monitoring.
- Process/service monitoring sebagai domain collector tersendiri. Informasi service hanya boleh muncul sebagai log OS yang memang termasuk sumber Ubuntu.
- Auto-remediation, restart service bisnis, failover, perubahan konfigurasi NGINX, firewall, routing, atau konfigurasi jaringan.
- Menjadi metrics backend, log backend, dashboard, alert manager, atau sistem retensi utama. Fungsi tersebut berada di Central.
- Membuat nilai sintetis, mengisi data kosong, atau menyatakan sumber tersedia padahal tidak dapat diakses.

## 4. Arsitektur minimal Agent

Agent menggunakan satu proses Go dengan modul collector terpisah secara logis. Setiap collector dapat gagal tanpa menghentikan collector lain. Komponen pengiriman tidak melakukan pengumpulan data; ia hanya menerima record yang telah dibentuk dan divalidasi.

| Komponen | Tanggung jawab terbatas |
| --- | --- |
| Agent Core (Go) | Memuat konfigurasi, mengelola lifecycle, menjalankan jadwal collector, identitas Agent, dan shutdown terkontrol. |
| NGINX Collector | Membaca sumber metrics dan log NGINX yang secara eksplisit dikonfigurasi/tersedia. |
| Network Collector | Mengambil counter interface dan peristiwa jaringan dari sumber Linux yang didukung. |
| Ubuntu Collector | Mengambil metrics host dan log OS dari sumber yang diizinkan. |
| Validator | Memeriksa schema, identitas, waktu, tipe, satuan, nilai numerik, dan kelengkapan record. |
| Local Spool | Menyimpan batch valid secara bounded sebelum ACK Central; menjaga retry dan idempotency. |
| Central Exporter | Mengirim batch melalui HTTPS dan memproses respons/ACK sesuai kontrak Central. |

Baseline implementasi adalah Go. Runtime produksi mengikuti ketentuan Agent-side yang telah disepakati: user sistem non-root `nadi-agent` dan systemd. Privilege tambahan hanya diberikan secara eksplisit untuk sumber yang memang memerlukannya; Agent tidak boleh berjalan sebagai root hanya untuk menyederhanakan implementasi.

## 5. Spesifikasi collector

### 5.1 NGINX Collector

Sumber data yang diizinkan:

- NGINX `stub_status` atau endpoint statistik lain yang telah tersedia dan dikonfigurasi oleh administrator.
- Access log NGINX dari path yang dikonfigurasi dan dapat dibaca oleh user Agent.
- Error log NGINX dari path yang dikonfigurasi dan dapat dibaca oleh user Agent.

Metrics minimum yang dikumpulkan jika sumber mendukung:

| Kelompok | Metrics / field | Aturan validitas |
| --- | --- | --- |
| Request | Request total/rate; status code count jika dapat dihitung dari access log | Counter kumulatif dibedakan dari rate. Rate dihitung dari dua sampel valid dan interval aktual. |
| Connection | Active, accepted, handled, reading, writing, waiting | Hanya dari stub_status/endpoint yang benar-benar tersedia; jangan mengarang nilai. |
| Latency | Request/upstream response time bila tercatat | Definisikan unit; parse hanya format log yang dikonfigurasi. |
| Error | Upstream error/timeout bila tercatat | Diturunkan dari log dengan parser yang diketahui; simpan parser/source metadata. |

Log minimum:

- Access log.
- Error log.
- Reload/configuration error hanya jika tercatat dalam sumber yang diizinkan.

Format access/error log tidak boleh diasumsikan sebagai satu format universal. Konfigurasi parser harus mencerminkan log_format aktual. Jika format tidak cocok, record ditandai gagal parse dan tidak boleh diubah menjadi metrics yang seolah valid.

### 5.2 Network Collector

Metrics minimum per interface yang tersedia:

| Metrics | Sumber utama | Validasi |
| --- | --- | --- |
| RX/TX bytes dan packets | Kernel interface counters (/sys/class/net atau netlink) | Counter non-negatif; rate hanya dihitung dari delta counter dan elapsed time. |
| RX/TX errors dan drops | Kernel interface counters | Counter non-negatif; nilai unavailable dibedakan dari nol. |
| Interface state | Operstate/carrier/netlink | Nilai harus berasal dari status interface aktual; interface diidentifikasi dengan nama dan index. |
| Throughput | Turunan dari RX/TX byte counter | Tidak boleh memakai satu sampel; tangani counter reset, interface reset, dan wrap sesuai lebar counter. |
| TCP metrics | Kernel counters/procfs/netlink sesuai implementasi | Kirim hanya field yang sumber dan semantiknya terdokumentasi. |

Log/peristiwa jaringan yang dapat dikumpulkan jika tersedia:

- Link/interface up atau down.
- Perubahan konektivitas/link yang tercatat oleh kernel atau network manager.
- Peristiwa networkd/NetworkManager yang tercatat di journal.
- Kernel network warning/error yang relevan.

Tidak semua Ubuntu menggunakan NetworkManager; sebagian menggunakan systemd-networkd atau konfigurasi jaringan lain. Collector wajib mendeteksi sumber yang tersedia dan melaporkan status capability, bukan menganggap seluruh provider aktif.

### 5.3 Ubuntu Collector

| Kelompok | Metrics minimum | Catatan validitas |
| --- | --- | --- |
| CPU | CPU time/counters; utilization hasil perhitungan delta | Jangan menyamakan load average dengan CPU utilization. |
| Load | 1/5/15 minute load average | Nilai dibaca dari sumber OS; bukan persentase CPU. |
| Memory | Total, available, used, buffers/cache bila tersedia; swap | Definisi used harus dinyatakan dan konsisten; hindari mengklaim available sama dengan free. |
| Filesystem | Total, used, available, utilization per mount | Tampilkan mount/device; hindari menghitung pseudo-filesystem sebagai disk biasa tanpa label. |
| Disk I/O | Read/write bytes dan operations; latency jika sumber mendukung | Counter delta dan unit harus eksplisit; latency tidak boleh ditebak. |
| Host identity | Hostname, OS release, kernel version, uptime | Nilai berasal dari host aktual; jangan gunakan nilai default palsu. |

Logs OS yang diizinkan:

- systemd journal yang relevan untuk host.
- Kernel logs.
- System boot/shutdown events.
- Service failure dan OOM events jika tersedia dari journal/kernel.
- Filesystem/storage errors yang tercatat.

Log autentikasi atau log yang berpotensi mengandung kredensial/PII tidak otomatis dikirim. Sumber dan facility yang diizinkan harus ditentukan melalui konfigurasi; redaction diterapkan sebelum record masuk spool.

## 6. Kontrak record telemetry dan provenance

Setiap record wajib membawa metadata yang cukup untuk menjawab: data apa, dari host mana, collector mana, diambil kapan, berasal dari sumber apa, dan bagaimana nilainya diperoleh.

| Field | Wajib | Aturan |
| --- | --- | --- |
| schema_version | Ya | Versi schema yang didukung. |
| event_id | Ya | ID unik stabil untuk record log/event; tidak berubah saat retry. |
| server_id / agent_id | Ya | Identitas resmi dari enrollment/konfigurasi Agent; bukan hostname sebagai pengganti ID. |
| source | Ya | Salah satu: nginx, network, ubuntu. |
| data_type | Ya | metric atau log. |
| timestamp | Ya | Waktu pengambilan/event dalam UTC RFC3339; simpan event time dan observed time bila berbeda. |
| name / message | Sesuai tipe | Metric memerlukan nama; log memerlukan pesan setelah redaction. |
| value / unit | Metric | Angka finite dan unit eksplisit; jangan mengubah unit diam-diam. |
| labels / attributes | Opsional | Label terbatas, stabil, tidak mengandung secret/PII, dan cardinality terkendali. |
| source_ref | Sangat dianjurkan | Path/log facility/interface/endpoint sumber yang menjadi provenance. |

Contoh record metric (ilustrasi schema, bukan data aktual):

```json
{
    "schema_version": "1.0",
    "server_id": "<server-uuid>",
    "agent_id": "<agent-uuid>",
    "source": "network",
    "data_type": "metric",
    "timestamp": "2026-12-16T05:00:00Z",
    "name": "network_rx_bytes_total",
    "value": 123456789,
    "unit": "bytes",
    "labels": {
        "interface": "ens18"
    }
}
```

## 7. Aturan validitas dan akuntabilitas data

- No fabrication: tidak membuat data dummy, mengisi missing value dengan nol, atau mengirim nilai default yang tidak diukur.
- Source traceability: setiap metric/log dapat ditelusuri ke file, kernel counter, procfs/sysfs, journal, atau endpoint sumber yang jelas.
- Timestamp integrity: timestamp valid, UTC, tidak kosong; catat waktu observasi untuk data yang timestamp event-nya tidak tersedia.
- Unit integrity: unit metric dinyatakan eksplisit; konversi harus deterministik dan diuji.
- Counter semantics: counter kumulatif tidak boleh dilabeli sebagai rate. Rate dihitung dari delta dua sampel dan elapsed time positif.
- Reset handling: jika counter menurun karena reboot/reset/interface replacement, tandai reset dan jangan menghasilkan delta negatif.
- Parse integrity: baris log yang gagal parse tidak boleh diam-diam dipetakan ke field yang salah. Simpan alasan parse failure sebagai status internal/diagnostik yang tidak membocorkan isi sensitif.
- Missing versus zero: sumber yang tidak tersedia, permission denied, unsupported, atau parse failure harus dibedakan dari nilai nol.
- Redaction: credential, token, password, session identifier, query sensitif, dan PII yang tidak diperlukan harus dihapus/masking sebelum spool.
- Bounded cardinality: label tidak boleh menggunakan nilai bebas ber-cardinality tinggi seperti URL lengkap, query string, atau alamat remote arbitrer sebagai label metric.
- Duplicate control: record/batch mempunyai ID stabil sehingga retry tidak menciptakan duplikasi yang tidak terkendali di Central.

## 8. Scheduling, checkpoint, spool, dan pengiriman

### 8.1 Scheduling

Setiap collector berjalan terpisah dan memiliki interval konfigurasi. Interval final dapat ditetapkan pada konfigurasi deployment; dokumen ini tidak mengunci angka interval sebelum uji beban dan kebutuhan Central disepakati. Pengumpulan log harus incremental, bukan membaca ulang file penuh setiap siklus.

### 8.2 Checkpoint dan log rotation

- File log menggunakan checkpoint yang menyimpan identitas file (misalnya device/inode), offset, dan metadata rotasi.
- Saat file di-rotate, collector harus mendeteksi file lama dan file baru tanpa melewatkan data yang belum dibaca.
- Checkpoint hanya dimajukan setelah record berhasil diproses dan masuk ke spool durable sesuai kebijakan.
- Journal collector menggunakan cursor journal yang persisten jika provider mendukung; jika tidak, dokumentasikan keterbatasan dan perilaku restart.

### 8.3 Local spool

- Hanya record yang lolos validasi dan redaction yang boleh masuk spool.
- Spool harus bounded berdasarkan ukuran dan/atau umur; nilai final ditetapkan melalui konfigurasi operasional.
- Data tidak dihapus hanya karena request berhasil ditulis ke socket atau mendapat status HTTP yang tidak dipahami.
- Batch tetap tersedia untuk retry sampai Central memberikan ACK yang didefinisikan kontrak API.
- Saat kapasitas penuh, Agent menerapkan kebijakan overflow yang terdokumentasi, menghasilkan diagnostic counter, dan tidak mengorbankan kestabilan host.

### 8.4 Central Exporter

- Mengirim metrics dan logs melalui HTTPS dengan validasi sertifikat TLS aktif; TLS 1.2 minimum dan TLS 1.3 diutamakan sesuai baseline NADI.
- Menggunakan authentication/credential Agent dan identitas header sesuai kontrak Central.
- Mendukung batch, compression, request ID, idempotency key, timeout, retry dengan exponential backoff dan jitter.
- Membedakan respons sukses, retryable failure, authentication/authorization failure, validation failure, dan conflict.
- Menghapus batch dari spool hanya setelah ACK yang secara eksplisit mengonfirmasi penerimaan batch/record.
- Tidak menganggap status HTTP 2xx saja sebagai bukti seluruh record diterima jika response body menyatakan partial rejection.

Master Architecture menyebut baseline API Central /api/v1/nadi serta operasi ingestion metrics dan logs, JSON eksternal, batch JSONL gzip, idempotency key, X-NADI-Agent-ID, dan X-NADI-Request-ID. Namun, request/response schema dan ACK final harus dicocokkan dengan implementasi Central aktual sebelum integrasi dinyatakan selesai. Agent tidak boleh mengarang endpoint atau payload final.

## 9. Security dan activation gate

- Agent berjalan sebagai user sistem non-root nadi-agent dan dikelola systemd.
- Monitoring operasional dan pengiriman telemetry hanya berjalan ketika status approval/activation yang diwajibkan NADI telah valid.
- Activation grant diverifikasi menggunakan Ed25519 dan terikat pada identitas serta masa berlaku yang benar; invalid, expired, atau revoked berarti fail closed.
- Spool tidak boleh menampung telemetry yang dikumpulkan di luar izin aktivasi. Tidak boleh mengumpulkan dahulu untuk dikirim setelah grant baru diterbitkan.
- Credential tidak boleh ditulis ke log. File konfigurasi/credential harus memiliki permission minimum.
- Agent tidak mengubah konfigurasi NGINX, firewall, network stack, systemd service bisnis, atau kebijakan OS secara otomatis.
- Jika sumber log memerlukan privilege tambahan, gunakan permission/read access yang disediakan administrator; jangan menjalankan seluruh Agent sebagai root.

## 10. Status collector dan pelaporan ketersediaan

| Status | Makna |
| --- | --- |
| available | Sumber dapat diakses dan pengumpulan berjalan. |
| partial | Sebagian metrik/log tersedia; bagian yang gagal disebutkan. |
| unavailable | Sumber tidak tersedia atau tidak dapat diakses. |
| unsupported | Platform/provider/format tidak didukung oleh build/config saat ini. |
| permission_denied | Sumber ada tetapi user Agent tidak memiliki izin baca. |
| parse_error | Data sumber ditemukan tetapi format tidak dapat diproses secara aman. |

Status tersebut adalah status capability/diagnostik, bukan telemetry palsu. Collector wajib melaporkan alasan keterbatasan tanpa membuat nilai metrik pengganti.

## 11. Acceptance criteria / Definition of Done

| ID | Kriteria penerimaan | Bukti minimum |
| --- | --- | --- |
| AC-01 | NGINX metrics dikumpulkan dari sumber aktual. | Uji pada NGINX aktif; cocokkan sampel dengan stub_status/log sumber. |
| AC-02 | NGINX access/error logs dibaca incremental. | Uji append, restart Agent, dan logrotate; tidak ada kehilangan/duplikasi tak terkendali. |
| AC-03 | Network counters benar per interface. | Bandingkan counter Agent dengan kernel counters pada waktu yang sama. |
| AC-04 | Network rate dihitung dari delta valid. | Uji dua sampel, interval, reset interface, dan counter reset. |
| AC-05 | Ubuntu metrics berasal dari sumber OS. | Bandingkan CPU, memory, filesystem, uptime dan disk counter dengan sumber OS. |
| AC-06 | Ubuntu logs berasal dari journal/kernel yang diizinkan. | Uji filter, cursor, restart dan redaction. |
| AC-07 | Record tidak valid ditolak. | Unit test untuk timestamp, identity, NaN/Inf, unit, schema dan source. |
| AC-08 | Collector saling terisolasi. | Matikan/invalidasi satu collector; dua collector lain tetap berjalan. |
| AC-09 | Central menerima metrics dan logs. | Integration test dengan Central aktual; verifikasi ACK dan data tersimpan. |
| AC-10 | Retry aman saat Central offline. | Putuskan jaringan, pulihkan, pastikan batch terkirim setelah ACK tanpa kehilangan yang tidak terlaporkan. |
| AC-11 | Activation gate dipatuhi. | Uji belum approved, grant valid, expired dan revoked. |
| AC-12 | Agent beroperasi non-root. | Uji service systemd dengan user nadi-agent dan permission minimum. |

## 12. Keputusan teknis yang belum boleh diasumsikan

- Format log_format NGINX yang benar-benar digunakan pada tiap server.
- Endpoint statistik NGINX tersedia atau tidak; Agent tidak boleh mengubah konfigurasi untuk mengaktifkannya.
- Provider network event yang aktif pada host (systemd-networkd, NetworkManager, atau lainnya).
- Permission final untuk membaca journal, kernel logs, NGINX logs, dan interface data.
- Interval collector, ukuran maksimal spool, retensi lokal, batch size, dan timeout final.
- Schema request/response ingestion serta ACK/partial-ACK Central yang aktual.
- Skema activation grant/credential aktual yang harus dipakai oleh Agent Core.

Keputusan terbuka diselesaikan melalui konfigurasi yang eksplisit atau change control. Tidak boleh diisi dengan asumsi diam-diam.

## 13. Kompatibilitas dengan dokumen NADI sebelumnya

Dokumen ini mengunci ulang ruang lingkup fungsional NADI Agent. Ketentuan terdahulu yang masih relevan tetap berlaku, termasuk runtime non-root, systemd, HTTPS/TLS, credential, activation grant Ed25519, fail-closed, redaction, bounded spool, retry/backoff, idempotency, dan larangan telemetry sebelum aktivasi.

Untuk ruang lingkup Agent, ketentuan yang lebih luas pada Master Architecture dan Agent-side Monitoring Specification—seperti Laravel Bridge, database, queue, scheduler, process engine, serta monitoring aplikasi—tidak termasuk dalam baseline fungsional Agent v2 ini. Dokumen ini tidak menghapus atau mengubah modul NADI Central secara otomatis. Setiap perubahan yang memengaruhi Central harus dicatat dan disetujui secara terpisah.

## 14. Change control

Penambahan collector/domain atau tanggung jawab Agent di luar empat fungsi inti memerlukan revisi dokumen ini. Perubahan internal yang tidak menambah fungsi (refactoring, optimasi performa, perbaikan bug, peningkatan validasi, dan kompatibilitas) diperbolehkan sepanjang tidak melanggar persyaratan normatif.

| Perubahan | Perlakuan |
| --- | --- |
| Menambah domain collector kelima | Memerlukan persetujuan pemilik proyek dan revisi baseline. |
| Mengubah schema telemetry | Memerlukan versioning dan kesepakatan kompatibilitas Central. |
| Mengubah endpoint/ACK Central | Memerlukan kontrak API dan integration test. |
| Mengubah interval/spool limits | Boleh melalui konfigurasi setelah uji kapasitas dan dokumentasi. |
| Refactor internal Go tanpa perubahan fungsi | Diperbolehkan dengan seluruh acceptance tests tetap lulus. |

## 15. Pernyataan baseline

**NADI Agent Core hanya bertanggung jawab atas: (1) pengumpulan metrics dan logs NGINX; (2) pengumpulan metrics dan logs Network; (3) pengumpulan metrics dan logs Ubuntu; dan (4) pengiriman seluruh telemetry valid yang tersedia dari ketiga collector tersebut ke NADI Central.**

Tidak ada fungsi inti kelima. Seluruh implementasi harus mengutamakan data yang benar, dapat ditelusuri, tidak direkayasa, aman, dan benar-benar diakui penerimaannya oleh NADI Central.

## Referensi

- NADI | Master Architecture, Technical Specification & Operational Rules, versi 1.0, 17 November 2026.
- NADI Agent | Agent-side Monitoring Specification, versi 1.0, 19 November 2026.
- Keputusan ruang lingkup NADI Agent v2: empat fungsi inti dan implementasi Agent Core menggunakan Go, 16 Desember 2026.
