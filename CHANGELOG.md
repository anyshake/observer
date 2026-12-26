# Changelog

Starting from v2.2.5, all notable changes to this project will be documented in this file.

## v4.13.0

### Release Notes

This release introduces **end-to-end streaming for waveform queries, helicorder rendering, exports, file downloads, and software upgrades**, substantially lowering peak memory usage so all services can run comfortably on memory-constrained devices.

It also adds **automatic hardware reconnection** when WatchCat is active, and **configurable login authentication settings** including CAPTCHA toggling, JWT lifetime, and a public login message.

### New Features

- Added automatic hardware reconnection to the WatchCat service when the serial or TCP link drops, retrying once per second up to a configurable timeout (2–300 s, default 30 s) while keeping Explorer subscriber buses alive across reconnects.
- Added configurable station authentication settings to toggle login CAPTCHA, set JWT token lifetime (1–168 hours, default 24 hours), and display an optional public login message before sign-in across all 24 interface languages.
- Added streaming SeedLink history backfill (`StreamHistory` via `slgo` v0.5.0) and expanded the SeedLink history window from 1 hour to 24 hours.

### Improvements

- Switched Helicorder plotting to `heligo` v0.3.0 streaming block rendering (`StreamBlocks` and `RenderFile`) with a single-pass multi-channel fan-out that renders all channels concurrently from one database scan, removing the `cache_storage` and `cache_path` settings.
- Streamed software upgrade downloads, zip extraction, and checksum verification through temporary files, and streamed MiniSEED and Helicorder asset downloads via `http.ServeContent` instead of loading entire files into memory.
- Streamed TXT, MiniSEED, and WAV data exports through bounded buffers—eliminating intermediate full-rate sample copies in WAV encoding—and added an explicit 1-hour export window limit.
- Removed the DAO-level query window limit so each service enforces its own window, clipped per-day shard queries to calendar day boundaries, switched Winston history queries to `SeisRecordsQueryEach`, merged FDSNWS `dataselect` records in place while streaming, and added concurrency and sample-count limits to Winston and FDSNWS `dataselect`.
- Replaced the `ristretto` JWT user role cache with a lightweight bounded TTL cache, removed the `ristretto` dependency, and reduced SQLite page cache usage (`cache_size(-8000)`, `temp_store(DEFAULT)`).
- Streamlined the home dashboard UI with health tile icons, a link quality tile, and cleaner status cards.
- Upgraded `tailscale.com` to v1.106.7 (updating Go to 1.27.4 and the Windows 7 legacy toolchain to v1.27.5-1), `heligo` to v0.3.0, and `slgo` to v0.5.0.
- Added a Contributor License Agreement (CLA) workflow and clarified AGPLv3 commercial use documentation.

### Bug Fixes

- Fixed Explorer protocol v3 GNSS decoding to discard partial records on timeline discontinuities so samples after a dropped or rejected packet are not shifted early.
- Fixed Forwarder `AT+REALTIME` command handling to reassemble commands split across TCP reads, accept LF-only terminators, process coalesced commands in order, and bound pending line buffers (#47).
- Fixed SQLite (`modernc`) transaction rollback after failed commits so subsequent write retries succeed cleanly.
- Fixed SAC export filenames using the station code instead of the location code.
- Fixed typos across log messages, service configuration descriptions, documentation, and identifiers.

## v4.12.0

### Release Notes

This release adds **GNSS status tracking** for Explorer devices that report GNSS diagnostics, and redesigns the home page around station health. The page shows data reception, time source, reception errors, services, packet throughput, and host resources.

It also fixes **missing samples in NTP mode**. Host clock jitter could shift packet timestamps by a few milliseconds, which made SeedLink clients drop or misplace single samples.

### New Features

- Added GNSS diagnostics reported by protocol v3 firmware: lock state, position fix, NMEA time validity, HDOP, satellite count, and time since the last PPS pulse.
- Added a GNSS status field to the device status GraphQL API.
- Added home page health tiles for data reception, time source, reception errors, and services.
- Added a packet throughput chart that shows packets per second over the last 10 minutes.
- Added a service status table with running state, restart count, and last start and stop times.

### Improvements

- Redesigned the home and realtime page headers to show the station name, station code, connection state, and last update time.
- Updated the host resources panel on the home page to switch between CPU and memory usage history.
- Updated realtime spectrograms to draw only the newest continuous stream of samples, so gaps no longer distort the display.
- Updated upgrade log messages to start with lower-case letters, matching other log messages.

### Bug Fixes

- Fixed packet delay values from protocol v3 firmware being read as signed integers. Delays above INT32_MAX are now accepted, and only UINT32_MAX is treated as unavailable.
- Fixed Explorer sample timestamps in NTP mode following host clock jitter. Protocol v1, v2, and v3 streams now keep a continuous sample timeline that slews toward the synchronized clock by at most 100 ppm, and restart the timeline only when the error stays above 50 ms for 2 seconds. GNSS mode still uses the timestamps reported by the device.
- Fixed MiniSEED recordings and exports depending on the time correction field for sample timing. Record start times now come from the continuous sample timeline and the time correction field is always zero, so all readers see the same start times.
- Fixed SeedLink streams dropping samples when the device sampling clock runs slightly fast, by upgrading `slgo` to v0.4.4.

## v4.11.1

### Release Notes

This release fixes **gaps in archived waveform data** that could appear after the database became slow or briefly unavailable. It also reduces how long history queries and expired-data cleanup occupy SQLite's only database connection.

### Improvements

- Updated history queries to read archived records in pages and release the database connection before processing each page.
- Updated expired waveform cleanup to delete records in bounded batches, so cleanup no longer holds the database for one long operation.
- Added diagnostics to archive write failures, including the batch time range, elapsed time, backlog size, and database connection pool usage.

### Bug Fixes

- Fixed retried archive writes failing on records that had already been stored after a timeout, which caused later records in the batch to be discarded.
- Fixed temporary database timeouts and lock errors counting toward the retry limit. These batches are now retried until the in-memory backlog limit is reached.

## v4.11.0

### Release Notes

This release adds **per-second PGA, PGV, and PGD measurements** to live and historical waveforms, with metadata-based instrument response correction. It also isolates archive writes from waveform reception and adds cancellation controls for software upgrades.

### New Features

- Added real-time **peak ground acceleration, velocity, and displacement** calculated from station metadata before waveform publication. Measurements are archived alongside raw samples and exposed through GraphQL and WebSocket APIs.
- Added ground motion readings beside live channel titles and time-based tooltips in live and historical waveform views. Values use four decimal places in gal, cm/s, and cm, with wrapping layouts for narrow panels and localized unavailable-data messages in all 24 interface languages. Older recordings remain readable without backfilling measurements.
- Added administrator controls to **cancel an ongoing software upgrade**, with automatic status polling and clearer progress and cancellation messages.

### Improvements

- Added streaming, pole-based instrument response correction for low-frequency geophone roll-off, normalized at the metadata sensitivity frequency and bounded by a high-pass filter. Flat-response channels retain sensitivity-only conversion.
- Moved archive inserts to a dedicated writer with bounded batches, insert timeouts, delayed retries, and a bounded final flush. The in-memory queue retains up to 1,800 records and logs dropped records during prolonged database failures.
- Improved frontend request cancellation handling and Markdown rendering for third-party license reports.

### Bug Fixes

- Fixed slow or stalled SQLite archive writes blocking the waveform subscriber and causing message delivery timeouts. Persistently failing batches are eventually discarded so newer records can proceed.
- Fixed live ground motion readings being clipped when chart panels are resized to narrow widths.

## v4.10.0

### Release Notes

This release adds **FFT amplitude spectra, resizable chart workspaces, and PNG workspace exports** to live and historical views. It also corrects Explorer v3 timestamp compensation and MiniSEED timing, and expands live waveform history.

### New Features

- Added optional **FFT amplitude spectra** alongside live and historical waveforms, calculated from the visible time range with a logarithmic frequency axis and background worker processing.
- Added **resizable chart workspaces** with remembered heights, keyboard controls, and PNG exports of the displayed chart panels.
- Added a custom waveform retention dialog supporting **10–300 seconds** in 10-second steps.

### Improvements

- Increased the WebSocket history buffer from 120 to 300 packets to support longer live waveform views.
- Refined chart panels, axis labels, drag and resize handling, and interface styling.
- Bundled map label glyphs and added versioned caching for map tiles and glyphs, with documentation for rebuilding map assets.
- Split GraphQL schemas and resolvers by domain and updated backend and frontend code generation configuration.
- Updated `heligo` to v0.2.3 and `mseedio` to v1.3.0.

### Bug Fixes

- Fixed Explorer v3 host timestamps and the GNSS clock shared with the NTP service ignoring firmware-reported sample latency. Delay metadata is now applied when valid and invalidated after configuration changes or MCU clock discontinuities.
- Fixed MiniSEED recordings and exports accumulating timestamp jitter between continuous packets. Records now follow the sample timeline while preserving real gaps and sample rate changes, store the applied time correction, and include blockette 1001 timing quality metadata.
- Fixed invalid persisted waveform retention values by normalizing them to the supported range and step.

## v4.9.0

### Release Notes

This release adds **manual software upgrades, third-party license information, and 13 additional interface languages**. It also limits web resource usage and fixes seismic arrival estimates, WAV export timing, and update checks.

### New Features

- Added administrator controls to check for and apply **official software upgrades** from the About Software page, with progress notifications and automatic restart after a successful manual upgrade. Manual upgrades can also run when the automatic updater is stopped.
- Added an **About Software** page visible to all users, with software information and a third-party license dialog containing separate, expandable Go and web library reports. Software update controls remain restricted to administrators.
- Added **Arabic, Burmese, Dutch, Hindi, Italian, Korean, Nepali, Persian, Portuguese (Brazil), Spanish (Spain), Thai, Ukrainian, and Vietnamese** translations.

### Improvements

- Deferred loading of settings tabs and Markdown rendering, and separated locale data into its own frontend bundle.
- Unified language and theme menu sizing, spacing, scrolling, and selection styles. Centralized component locale mappings with explicit English fallbacks where translations are unavailable.
- Added HTTP connection limits and read timeouts, bounded login challenge and nonce state, and limited authentication request sizes and challenge generation per source address. Challenge limits use the TCP peer address rather than forwarded IP headers.
- Added GraphQL request size, complexity, depth, and execution limits, with bounds on concurrent historical waveform queries and their result sizes. Added write deadlines to service notification streams.
- Added automated Markdown license reports for Go and web dependencies, including bundled FDSN web assets. Go reports are generated for the target platform and written to the built frontend before the application is compiled.
- Improved FRP control connection diagnostics and aligned the yamux dependency with FRP's fork.
- Updated GitHub Actions dependencies and standardized frontend CI builds on Node.js 24.

### Bug Fixes

- Fixed missing deep S-wave estimates by upgrading `travel` to v0.0.2. S-wave estimates now use the earliest available S, SKS, or SKIKS arrival.
- Fixed unavailable P/S estimates appearing as arrivals before the earthquake origin time. Unavailable estimates now have dedicated messages and are excluded from waveform query time ranges.
- Fixed WAV exports omitting the duration of the last data packet, failing with a single packet, and exporting silent data as empty audio. Playback now consistently uses the intended 30× speed ([#43](https://github.com/anyshake/observer/pull/43)).
- Fixed update checks repeatedly probing the same blocked DNS endpoints after cancellation, and allowed later resolver batches more time to complete.
- Fixed clipboard operations failing when the browser exposes but rejects the Clipboard API, including fallback handling for multiline text and accurate success reporting.
- Fixed the About Software copyright year being hardcoded instead of following the current year.

## v4.8.0

### Release Notes

This release adds **FDSN Station and DataSelect web services** with access key management. It also unifies the service lifecycle with context-aware cancellation, which makes startup interruption and shutdown more reliable.

### New Features

- Added authenticated **FDSN Station and DataSelect web services** under `/fdsnws`, including built-in query pages. The services are disabled by default and can be enabled in station settings without a restart.
- Added administrator management of **FDSN access keys** with optional expiration, revocation, and last request tracking. Keys are shown only once and stored as SHA-256 hashes.

### Improvements

- Unified service start, stop, and restart handling with context-aware cancellation, panic recovery, and consistent running status.
- Made database operations, HTTP requests, seismic event queries, data exports, and purge jobs cancellable during shutdown.
- Updated Go dependencies including `gin` and `frp`, and expanded lifecycle, transport, and race regression tests.

### Bug Fixes

- Fixed interrupting startup during hardware initialization or time synchronization leaving database connections and other resources unreleased.
- Fixed data races and goroutine leaks in serial and TCP transports, the forwarder, the Tailscale proxy, and WebSocket connections.
- Fixed the pprof server and DNS clients not being closed on shutdown, and service management requests restarting modules after shutdown began.
- Fixed StationXML metadata reporting a fixed 250 Hz input sample rate instead of the configured sample rate.

## v4.7.2

### Release Notes

This maintenance release fixes SeedLink data gaps and refines web interface styling and theme support.

### Improvements

- Updated frontend dependencies and simplified shared utility classes.

### Bug Fixes

- Fixed SeedLink data gaps by upgrading `slgo` to v0.4.3.
- Fixed map theme updates, status badge styling, and data grid border colors.

## v4.7.1

### Release Notes

This release adds **light, dark, and system themes** and **executable backup management** in the web interface. It also improves encrypted DNS resolution, live connection recovery, and upgrade verification, with fixes for waveform gaps, update notifications, and service shutdown.

### New Features

- Added selectable **light, dark, and system themes** with a remembered browser preference. System mode follows operating system theme changes, with consistent colors across charts, spectrograms, maps, and other interface elements.
- Added administrator controls to list executable backups left by upgrades and selectively remove them from the settings page, including file sizes, modification times, and removal results.

### Improvements

- Reworked **DNS resolution** for update checks and seismic data sources with reusable resolver pools, bounded discovery concurrency, preferred healthy endpoints, failure backoff, and context-aware cancellation.
- Expanded the built-in **DNSCrypt, DNS-over-HTTPS, and DNS-over-TLS** resolver catalog and removed automatic plaintext UDP fallback.
- Strengthened DNS response validation, DNSCrypt certificate validation and refresh, and DNS-over-HTTPS response and redirect checks.
- Improved **WebSocket connection recovery** with heartbeat monitoring, connection timeouts, exponential reconnect backoff, and handling of browser connectivity and tab visibility changes. Incoming message sizes are now bounded, including decompressed payloads.
- Required **SHA-256 checksums** when verifying downloaded upgrades and synchronized upgrade status updates and executable replacement operations.
- Consolidated shared frontend styles and components, expanded lifecycle and network regression test coverage, and updated the `slgo` and `spectrogram-js` dependencies.

### Bug Fixes

- Fixed update check failures lacking a dedicated status, rejected invalid version metadata, and corrected manual-upgrade notices to compare versions numerically and account for the minimum required release.
- Fixed HTTP POST retries reusing consumed request bodies and ignoring the configured retry interval, closed response bodies on unsuccessful requests, and removed unnecessary delays after the final failed attempt.
- Fixed waveform downsampling drawing lines across missing or non-finite data intervals.
- Fixed startup and shutdown synchronization in discovery, FRP, and QuakeSense services to wait for active loops and avoid goroutine tracking races.
- Fixed CAPTCHA images using a transparent background, preserving readability against dark interface backgrounds.

## v4.7.0

### Release Notes

This release adds **all-channel MiniSEED export** and reduces work during live and historical waveform rendering. It also corrects spectrogram defaults for physical channel positions and expands automated test coverage.

### New Features

- Added a `*` channel option for MiniSEED exports, allowing all available channels to be included in one file. SAC, TXT, and WAV exports continue to require a single channel.

### Improvements

- Reduced repeated sorting, copying, and redraws in real-time waveform and spectrogram views, including when a display mode is inactive.
- Reduced data preparation work for historical waveform and spectrogram views.
- Replaced shifting WebSocket history storage with a bounded ring buffer while preserving replay order.
- Expanded Go unit tests across hardware protocols, services, API routes, and utilities; added a race-enabled `make test` target and CI job.
- Updated Go dependencies and source build instructions.

### Bug Fixes

- Fixed real-time and historical spectrogram default ranges using channel list positions instead of physical channel IDs, which could assign the wrong range when channels were reordered or disabled.

## v4.6.1

### Release Notes

This release focuses on **seismic query efficiency, time synchronization reliability, and Tailscale compatibility**. It fixes a panic that could occur when querying seismic events after enabling Tailscale, adds configurable SeedLink compression, and improves waveform processing and the web interface.

### New Features

- Added selectable **STEIM-1 and STEIM-2 compression schemes** for SeedLink streams, with STEIM-1 as the default when compression is enabled.

### Improvements

- Reworked historical waveform queries to process database records incrementally, reducing memory usage in data exports, GraphQL queries, helicorder rendering, and SeedLink playback.
- Added cancellation support to waveform queries and reduced unnecessary copies when decoding stored channel data.
- Optimized **NTP synchronization** with preferred-source selection, polling limits, failure backoff, and consensus-based offset estimation to reduce network requests and reject disagreeing measurements.
- Added NTP progress logging and cancellation-aware shutdown, including cleanup after failed Explorer initialization.
- Refreshed the login page and improved dialog scrolling, mobile viewport sizing, and safe-area spacing.
- Expanded unit test coverage for core components, hardware protocol handling, authentication, and network helpers.

### Bug Fixes

- Fixed a panic that could occur when querying **seismic events with Tailscale enabled**, caused by assuming the global HTTP transport was always a `*http.Transport`. HTTP requests now use a dedicated reusable transport without modifying the global transport.
- Fixed **FDSN event parsing** to preserve commas and quoted location names, reject incomplete records, and display epicenter coordinates when the location name is missing.
- Fixed XML escaping in **StationXML and SeisComP metadata** for values containing special characters.
- Fixed concurrent FIFO reads and packet peeking, and added validation for invalid buffer sizes.
- Fixed seekable-buffer read position updates, end-of-file handling, invalid seek offsets, and writes beyond the current data length.
- Fixed DNS-over-UDP queries applying the requested timeout only after the query completed.
- Fixed semantic version comparisons for numeric and multi-part prerelease identifiers.
- Fixed uninitialized or cleared caches potentially being treated as valid with very long expiration periods.

## v4.6.0

### Release Notes

This release expands **secure remote access, real-time service notifications, and MiniSEED flexibility**. AnyShake Observer can now join Tailscale or Headscale networks through an embedded node, exposing the web interface and selected local TCP or UDP services without requiring a separate Tailscale daemon.

The web dashboard now receives authenticated live service notifications, with QuakeSense earthquake detections shown directly in the browser. MiniSEED output gains selectable STEIM-1 and STEIM-2 compression, and the interface is now available in Spanish (Mexico).

### New Features

- Added an embedded **Tailscale VPN service** with configurable hostname, coordination server, authentication key, and TCP/UDP port forwarding.
- Added **Headscale compatibility** through support for custom coordination server URLs.
- Added authenticated **Server-Sent Events (SSE) service notifications** with automatic browser reconnection and severity-based toast messages.
- Added configurable **QuakeSense web notifications** for detected seismic events.
- Added selectable **STEIM-1 and STEIM-2 compression schemes** for generated MiniSEED files, with STEIM-1 as the default compressed format.
- Added **STEIM-1** as an option when exporting waveform data in MiniSEED format.
- Added **Spanish (Mexico)** localization to the web interface.

### Improvements

- Persisted Tailscale node identity in the application database so subsequent starts can reconnect without reusing the authentication key.
- Reworked waveform event delivery with bounded per-subscriber queues and explicit overflow policies, preventing slow consumers from blocking real-time data processing.
- Added connection write timeouts and slow-client handling to the TCP forwarder and SeedLink services.
- Improved service shutdown and subscription cleanup across waveform consumers.
- Updated the legacy Windows 7 Go toolchain used by the release workflow.

## v4.5.2

### Release Notes

This release focuses on **authentication hardening, file access security, and service reliability**. The authentication flow now uses stronger cryptographic safeguards and bounded in-memory state, while waveform asset access validates paths and symlinks more strictly. QuakeSense processing gains broader trigger and filter support with stronger configuration validation, and several startup, timing, and build issues are resolved.

### Improvements

- Hardened authentication and bounded in-memory login state for improved security and reliability.
- Strengthened waveform asset access validation and file router error handling.
- Replaced the QuakeSense signal-processing dependency and added support for classic, delayed, and recursive STA/LTA triggers, Z-detection, and IIR filters.
- Added validation for finite and valid QuakeSense windows, trigger thresholds, frequency ranges, filter types, and sample rates.
- Improved QuakeSense event timestamp calculation, MQTT option handling, and cleanup after service termination.
- Made Job Tracker completion timestamps consistent with the configured time source and corrected its logger module name.
- Updated Go dependencies and the Node.js setup action used by CI and Docker workflows.

### Bug Fixes

- Fixed initialization of missing settings whose configuration version is non-zero.
- Fixed password hashing error handling during user creation and password updates.
- Fixed a GraphQL build failure caused by the password hashing API update.

## v4.5.1

### Release Notes

This release delivers **helicorder performance improvements, extended data management controls, and mDNS service discovery enhancements**.

The helicorder service gains a configurable waveform cache backend, allowing operators to choose between disk-based, in-memory, or disabled caching to match their deployment constraints. Data management now exposes a date-range purge operation, complementing the existing full-purge option with a more surgical approach to reclaiming storage. The mDNS discovery service is extended to optionally advertise SeedLink, Winston, and TCP forwarder endpoints, and now continuously monitors their runtime state to keep advertisements in sync with actual service availability.

### New Features

- Added **configurable helicorder cache storage mode**, supporting disk (indexed temporary files), memory, and disabled options.
- Added **date-range data purge**, allowing seismic waveform records to be deleted by specifying a start and end date.
- Extended **mDNS discovery** to optionally broadcast SeedLink, Winston Wave Server, and TCP forwarder service endpoints on the local network.
- mDNS discovery now **periodically scans the runtime state** of advertised services, registering new entries when services come online, updating port advertisements when ports change, and unregistering entries when services go offline.

### Improvements

- Helicorder disk cache uses an indexed binary format, minimizing I/O during span lookups for historical waveform rendering.
- Spectrogram color map is now **user-selectable** from an extended palette (viridis, inferno, grayscale, jet, hot, cool, spring, summer, autumn, winter, bone).
- Date-range purge operations run with bounded concurrency across sharded waveform tables to avoid excessive database contention.

## v4.5.0

### Release Notes

This release expands **protocol interoperability, deployment security, and visualization capabilities**, highlighted by a built-in **Winston Wave Server**, embedded **vector map tiles**, and additional **spectrogram color schemes**.

The Winston service allows Earthworm-compatible clients and tools such as Swarm to query waveform data directly from AnyShake Observer. Recent data is served from a configurable in-memory ring buffer for low-latency access, while older requests fall back to archived database records. This release also strengthens WebSocket authentication, improves NTP throughput, and refines earthquake event handling throughout the application.

### New Features

- Added a built-in **Winston Wave Server protocol** service for compatibility with Earthworm-based clients and seismic analysis tools such as Swarm.
- Added a configurable **Winston waveform ring buffer**, retaining 10 minutes of recent data by default for fast short-period queries and falling back to archived database records when needed.
- Replaced raster map assets with embedded **vector map tiles**, improving map rendering flexibility and reducing frontend asset overhead.
- Added more **spectrogram color map schemes** for both real-time and historical waveform views.
- Added display of actual estimated **P-wave and S-wave arrival times** in earthquake event details.
- Added **settings tab persistence**, restoring the previously selected tab when returning to the settings page.
- Added county-level descriptions for supported Taiwan earthquake events instead of displaying raw coordinates.
- Added additional **systemd security hardening** and filesystem isolation options to the bundled service unit.

### Improvements

- Improved **NTP server throughput** with larger UDP buffers, bounded packet queues, and concurrent request workers.
- Migrated the logging backend to **zerolog** for more consistent and efficient structured logging.
- Moved WebSocket credentials out of URL query parameters and into the **WebSocket subprotocol header**, reducing accidental token exposure.
- Improved earthquake event caching with typed caches and synchronized refresh behavior to prevent duplicate upstream requests under load.
- Updated the **Sichuan Earthquake Administration** data source to use the Wolfx API.
- Improved historical event lookup by storing event results as keyed objects and refining event selection behavior.
- Refined spectrogram interactions, modal layouts, and frontend event handling for better usability.

### Bug Fixes

- Fixed WebSocket connection failures in **Google Chrome** caused by authentication subprotocol handling.
- Fixed cache stampedes during concurrent seismic event queries.
- Fixed **CENC earthquake data source** parsing and availability issues.
- Fixed helicorder channel selection when channel order differs from the global station configuration.
- Fixed incorrect channel-code index matching in plot data processing.
- Fixed settings pages initializing with the wrong active tab.
- Fixed several earthquake event list and modal data consistency issues.

## v4.4.0

### Release Notes

This release focuses on **LAN accessibility and deployment security**, introducing **mDNS-based local network discovery** and a stronger authentication pipeline.

With built-in **mDNS discovery**, AnyShake Observer can now be found more easily on the same local network without manual IP lookup, improving setup convenience in home and lab environments. In parallel, authentication and runtime hardening updates improve reliability across both plain HTTP and constrained deployment scenarios.

### New Features

- Added **mDNS local network discovery**, allowing clients on the same LAN to discover AnyShake Observer instances automatically.
- Added **Proof-of-Work (PoW) validation** in authentication flow to improve resistance against abusive login traffic.
- Implemented **AES-GCM + RSA hybrid login** support over plain HTTP environments.
- Added support for running the Observer service as **`nobody`** for reduced privilege operation.
- Added **spectrogram zoom in/out** support in the web frontend.
- Introduced **`schema_version`** table for future database migration compatibility.

### Improvements

- Improved frontend localization consistency by merging and refining translation resources.
- Cached user status data to reduce repeated computation and improve response performance.
- Reduced hard-coded keys in code paths to improve maintainability.
- Refined active menu item styles for better UI consistency.

### Bug Fixes

- Fixed login failures in specific **plain HTTP** deployment environments.
- Fixed CI build failure in release pipeline.
- Fixed database migration behavior by using the explicitly specified table name.

## v4.3.4

### Release Notes

This release focuses on **MQTT connectivity robustness and operational convenience**, introducing **configurable MQTT Client ID support** and **in-app restart capability**.

By allowing explicit control over the **MQTT Client ID**, AnyShake Observer can now avoid client collisions and better integrate with managed brokers and shared infrastructures. In addition, the new **in-app restart mechanism** improves maintainability by enabling controlled restarts without external process management.

### New Features

- Added support for **configurable MQTT Client ID**, allowing users to explicitly define the client identifier used when connecting to the MQTT broker.
- Added support for **in-app restart**, enabling the service to restart itself without external supervisors or manual intervention.

## v4.3.3

### Release Notes

This is a **minor performance and stability release** focused on **UI responsiveness** and **upgrade robustness**.

The main highlight is **spectrogram rendering optimization**, significantly improving smoothness and reducing frame drops during real-time visualization. In addition, several **upgrade and startup edge cases** have been tightened to avoid misleading states and permission-related failures.

### Improvements

- Optimized **spectrogram rendering pipeline**, improving **frame rate and interaction smoothness** during real-time display.
- Reduced unnecessary redraws in the frontend, lowering CPU usage under continuous data streams.

### Bug Fixes

- Fixed **upgrade status priority logic**, ensuring correct status reporting when multiple upgrade conditions overlap.
- Added **write permission checks before startup** to prevent silent failures during initialization.
- Explicitly specified **HTTPS scheme in CSP sources**, avoiding mixed-content and policy resolution issues in some browsers.

## v4.3.2

### Release Notes

This release introduces **configuration flexibility and frontend observability improvements**, focusing on **custom sensor adaptability** and **web-based data visualization**.

By allowing users to define **custom sensor parameters**, AnyShake Observer can now better support experimental setups. In parallel, the **web frontend gains spectrogram viewing capability**, improving real-time signal inspection directly from the browser without requiring local analysis tools.

### New Features

- Added support for **custom sensor parameters**, enabling flexible definition of sensor characteristics beyond predefined device profiles.
- Added **spectrogram viewer** to the **web frontend**, allowing users to visualize frequency-domain data directly in the browser.

### Bug Fixes

- Removed unavailable earthquake event data sources: **Sichuan Earthquake Administration (Bulletin)**, **Australian Passive Seismic Server**.

## v4.3.1

### Release Notes

This is a **minor bugfix release** focused on **data correctness and metadata accuracy**, addressing issues discovered after v4.3.0.

### New Features

- Support **E-C131G** device metadata.

### Bug Fixes

- Fixed **sign extension for 24-bit signed integer data**, correcting decoding errors caused by non-standard integer width.
- Updated **device gain values** to ensure metadata accuracy and correct amplitude scaling.

## v4.3.0

### Release Notes

This release focuses on **reliability, maintainability, and long-term operability**, with a strong emphasis on **automatic upgrade infrastructure**, **time synchronization precision**, and **network robustness**.

The introduction of a **fully integrated automatic upgrade mechanism** significantly reduces maintenance overhead, allowing AnyShake Observer to stay up to date with minimal user intervention. At the same time, continued refinements to **NTP, GNSS time handling, and clock drift compensation** further improve timestamp accuracy in both online and offline deployments.

This version also delivers multiple **stability fixes** across protocol handling, metadata accuracy, and connectivity edge cases, ensuring smoother long-term operation in production environments.

### What’s New

With this release, AnyShake Observer gains the ability to **self-update safely and predictably**, including version compatibility checks and support for pre-release channels. Time synchronization logic has been further refined to better handle **local clock drift**, **network latency**, and **unstable environments**, while new mechanisms improve **real-time data forwarding and observability**.

Several internal refactors improve correctness and reduce subtle failure modes, particularly in **device metadata, file handling, and protocol behavior**.

### New Features

- Implemented **automatic upgrade system**, enabling seamless version updates.
- Added support for **pre-release versions** in the build and upgrade pipeline.
- Enabled treating **Git tags as latest releases** for version resolution.
- Introduced **real-time data forwarding**, allowing external consumers to subscribe to live streams.
- Added **manual delay control** for the built-in NTP server.
- Improved **NTP server accuracy**, including higher-precision reference handling.
- Set **GNSS as NTP server refid**, improving traceability and diagnostics.
- Enhanced **clock drift compensation** to better handle long-running deployments.
- Improved **time synchronization accuracy** under unstable local clocks.
- Added **latest log viewing** support via internal logging refinements (infrastructure side).

### Bug Fixes

- Fixed **connectivity issues with CWA data source**, improving reliability.
- Corrected **gain values for accelerometer metadata**.
- Fixed **file ID changes** caused by list updates.
- Resolved **TCP read blocking** issues.
- Fixed **incorrect gain factors** in device metadata.
- Fixed **Docker build failures** and related build inconsistencies.
- Corrected **versioning and build flag handling** issues.
- Fixed **protocol handling regressions** affecting frame stability.
- Resolved **time drift issues** in NTP mode under certain conditions.
- Fixed **typos in logs and diagnostics output**.
- Improved robustness of **local clock drift handling** to prevent cascading timestamp errors.

## v4.2.0

### Release Notes

This release brings a wide range of **time synchronization enhancements, stability improvements, and new data sources**. The configuration field `ntpclient.endpoint` is now deprecated and replaced by **`ntpclient.pool`**, enabling synchronization with **multiple NTP servers** for significantly improved network time accuracy. At the same time, the synchronization mechanism has been further refined, taking overall **stability and precision** to the next level.

Our **crowdfunding campaign has successfully concluded**, and we sincerely thank every supporter — your trust and encouragement continue to drive us forward. With this milestone achieved, we are now preparing to enter **mass production**, moving ahead with confidence toward the official **shipment of AnyShake**.

### What’s New

This version achieves **complete independence from the system clock** — even if the system time experiences large jumps, the internal clock of AnyShake Observer remains unaffected. In **GNSS mode**, the software can now run **entirely offline** and also act as an **NTP server** for other devices on the local network. For example, if there are devices in your LAN without GNSS capability but still requiring **high-precision time synchronization**, you can simply point their NTP address to AnyShake Observer.

In addition, this update introduces several **new seismic data sources**, further expanding available monitoring channels.

### New Features

This release introduces **major improvements in time handling, data sources, and usability features** to make AnyShake Observer more reliable and versatile across deployment scenarios.

- Added **Mexican National Seismological Service** data source.
- Improved **tolerance to timestamp jitter**.
- Implemented reliance on **monotonic time**, completely removing dependency on the system clock.
- Introduced an **NTP forwarding service**, allowing the system to act as a **Stratum 1 time source**.
- The **Web panel** now supports viewing the latest logs.
- Achieved **higher-precision timestamps**.
- In **GNSS mode**, NTP synchronization can now be skipped to allow **fully offline operation**.
- Added **Polish translation** ([#33](https://github.com/anyshake/observer/pull/33)).
- Optimized **browser rendering styles on Windows**.
- Added **British Geological Survey (BGS)** data source.
- Changed configuration from `ntpclient.endpoint` to **`ntpclient.pool`**, enabling synchronization with multiple NTP sources.

### Bug Fixes

This version also delivers **critical stability fixes and platform compatibility improvements**, ensuring more robust performance under diverse conditions.

- Fixed **build failure and availability on Windows 7**.
- Program now returns **error code 1** on fatal errors, allowing external shells to capture and handle it.
- Allowed **unlimited systemd restart attempts**, especially useful when USB serial ports are disturbed.
- Fixed **buffer overflow issue in Protocol v3** that could cause a panic.
- Added **dynamic compensation in NTP mode** to correct time drift caused by oscillator frequency deviation.
- In **GNSS mode**, host time is now always synchronized with AnyShake Explorer.
- Implemented **link delay compensation** during transmission.
- Added **DNSCrypt-based resolution** of `scweb.cwa.gov.tw` to avoid **DNS spoofing in China**.
- Fixed **SQLite compatibility issues** on platforms such as Windows 386.
- Resolved a **Protocol v2 defect** that could cause infinite synchronization attempts.

## v4.1.0

### Release Notes

This update continues our mission to make seismic monitoring more powerful, accessible, and secure. It adds key network and time-handling improvements, introduces better fault tolerance, and enhances QuakeSense detection flexibility. With this release, AnyShake Observer becomes even more robust in various deployment environments.

#### Crowdfunding Now Live!

Don’t miss out on the launch of **AnyShake Explorer** — our open-source, high-performance seismic acquisition hardware. Available now on Crowd Supply: [www.crowdsupply.com/senseplex/anyshake-explorer](https://www.crowdsupply.com/senseplex/anyshake-explorer)

### What’s New

This version delivers major reliability enhancements to time synchronization, networking flexibility, and QuakeSense analytics. It also features UI polish, bug fixes, and better compatibility across diverse user environments.

### New Features

- Integrated **FRP (Fast Reverse Proxy)** client service for connecting devices behind NAT/firewall.
- Built-in **public FRP server** support for quick remote access without external configuration.
- Added **support for custom TLS settings** to improve secure deployment scenarios.
- **Random topic assignment** in QuakeSense for enhanced event stream handling in distributed setups.

### Bug Fixes

- Fixed **time offset issues after system hibernation (e.g., on battery powered laptops)**, ensuring consistent timestamps.
- Improved **NTP mode accuracy** under varying system load conditions.
- Resolved a bug causing **FRP connections not to close cleanly**, preventing potential resource leaks.
- Fixed **login error prompts** to show more informative messages on failure.
- Normalized comparison logic between **null values and empty arrays**, reducing edge case errors.
- Moved potentially blocking code into goroutines to **ensure timeout mechanisms work properly**.
- Removed an **invalid protocol entry** to prevent runtime parsing issues.
- Corrected several **minor typos and documentation mismatches**.
- Refined **login error UI** for better user experience.
- Removed **background colors** on images for a cleaner visual presentation.
- Applied minor **style and layout adjustments** for consistent appearance.

## v4.0.3

### Release Notes

This patch release focuses on improving stability, performance, and overall robustness. It resolves several critical issues, including a potential crash in the helicorder module, and introduces subtle improvements to the application's lifecycle management and UI.

### What’s New

This update enhances reliability during seismic clip exports and real-time data handling, ensuring smoother operation in both background services and user interactions.

### New Features

- Added **timeout control** for service modules to prevent indefinite blocking and ensure smoother background operations.
- Introduced a **timeout threshold** for program exit, improving stability during abnormal shutdown scenarios.

### Bug Fixes

- Fixed **FIR filter issues** in the QuakeSense module and WAV audio export to restore accurate signal processing.
- Corrected a UI issue where **buttons did not reset** properly after submitting field settings.
- Fixed a critical **integer divide by zero** error in the helicorder module that could cause application crashes during rendering.
- Validated **helicorder settings** before applying them to prevent runtime configuration errors.
- Improved system resilience by adding **connectivity checks** before reporting status.
- Normalized **string comparisons** to avoid subtle logic errors.
- Updated **broken documentation links** for easier access to support materials.
- Applied **minor style adjustments** for improved visual consistency.

## v4.0.2

### Release Notes

This patch release focuses on reliability improvements and critical bug fixes. It introduces STEIM2 compression support for MiniSEED export and resolves issues affecting helicorder rendering and token expiration.

### What’s New

Enhancements in this version contribute to better performance, interoperability, and system integrity, especially when exporting seismic clips and managing real-time data views.

### New Features

- Added support for exporting **MiniSEED clips with STEIM2 compression**, fixing Waves' compatibility issue on INT32 encoding.

### Bug Fixes

- Fixed a **division by zero** error in the helicorder generator under certain data conditions.
- Corrected an issue where **temporary tokens never expired**, improving session security and compliance.

## v4.0.1

### Release Notes

A minor but essential update focusing on stability, performance, and new regional data support. This release continues our commitment to delivering high-quality, open-source seismic monitoring software.

### What’s New

This version includes critical bug fixes, UI improvements, and a new data integration, further enhancing the reliability and usability of the AnyShake Observer platform.

### New Features

- Added **Thai Meteorological Department** as a new data agency, expanding regional data support.
- Enhanced UI to **highlight unsaved changes**, reducing the risk of accidental data loss.
- Optimized **error handling** for more robust system behavior.

### Bug Fixes

- Fixed a link error with **Go 1.24.3** that could cause build failures on Darwin.
- Prevented unnecessary **message bus re-creation**, improving runtime stability.
- Corrected **translation keys** for more accurate localization.

## v4.0.0

### Release Notes

We are proud to announce **AnyShake Observer v4.0.0**, a major release that marks a transformative step forward in our seismic monitoring software. This update is **incompatible with all previous versions** due to significant architectural changes and feature enhancements.

#### Now crowdfunding on CrowdSupply

Alongside this release, we are launching the **AnyShake Explorer**, a fully open-source, low-cost, and reliable seismic data acquisition device. Designed for researchers, hobbyists, and professionals alike, the Explorer integrates seamlessly with AnyShake Observer and sets a new standard for affordable and powerful seismology tools.

### What’s New

This version represents a leap forward in terms of **usability, security, reliability, and functionality** — setting a new benchmark in open-source seismic software.

### New Features

- Simplified deployment with just **40 lines of configuration** to get started.
- Full support for **legacy v1**, **mainline v2**, and **latest v3 protocols** used by AnyShake Explorer.
- Enhanced coroutine lifecycle management to ensure clean, stable module operations.
- **Multi-channel sampling** support to accommodate new Explorer variants with both 3-axis geophones and 3-axis accelerometers.
- Efficient waveform data archiving and fast querying for reduced CPU overhead.
- Export station metadata in **SeisComp XML** and **FDSNWS StationXML** formats for Explorer devices.
- Upgraded API architecture combining **GraphQL + RESTful** interfaces.
- WebSocket endpoints now support **120 seconds of historical waveform data**, reducing chart fill time.
- Data export now includes both **TXT (for MATLAB)** and **WAV (for audio sharing)** formats.
- Fully redesigned and optimized UI — **minimalist design with smoother performance** even under large data volumes.
- Web interface now supports editing station metadata and managing coroutine services dynamically.
- Customizable waveform panel layout via drag/zoom actions — with memory and locking features.
- Introduced **QuakeSense service**: earthquake detection using **Classic STA/LTA** and **Z-Detect**, with rapid alerts via **MQTT**.
- Helicorder images can now be saved in **PNG** format (previously only SVG).
- Removed deprecated seismic event data APIs.
- Improved **SeedLink protocol** stability.
- Added **multi-language support** with translations in 9 languages.

### Bug Fixes

- Resolved high CPU usage issue caused by "empty-run" behavior after Explorer device disconnection.
- Fixed significant time offset when AnyShake Observer starts before Explorer under NTP mode.
- Resolved decoder thread crash when receiving delayed data via serial-to-TCP device.
- Fixed numerous potential data race issues for improved multithreaded stability.

---

## v3.6.1

### Bug Fixes

- Disable waveform normalization completely.
- Disable compression for exporting MiniSEED in history service.

## v3.6.0

### Bug Fixes

- Fixed incorrect coordinates when legacy mode enabled.

### New Features

- Support customizing helicorder image size, waveform scale and samples per span.

## v3.5.0

### New Features

- Provide an option to disable MiniSEED compression.

## v3.4.6

### Bug Fixes

- Handle coordinates correctly when by hot switching.

### Chore

- Update copyright and email address.

## v3.4.5

### Bug Fixes

- Fixed device ID calculation when it is not set on AnyShake Explorer.
- Fixed the issue of not being able to reconnect to AnyShake Explorer after hard reset.
- Support GNSS mode enabling or disabling by hot switch.

### Chore

- Update logotypes for AnyShake.
- Disable waveform normalization.

## v3.4.4

### CI/CD Changes

- Added precompiled packages for ARMv5 devices.

### Bug Fixes

- Determine if eligible to enable cache to aviod OOM.
- Discard record that sample rate jitters in history.
- Load dummy settings if service configration field not found.

### Chore

- Added the code of conduct.
- Skip empty files when getting file list.
- Set archiver clean interval to 1 hour.

## v3.4.3

### New Features

- Display progress for helicorder tasks in frontend.

### Refactor

- Plot helicorder hourly for some weak devices.
- Split helicorder line into multiple segments when gap occurs.

## v3.4.2

### Refactor

- Reduced memory usage when plotting helicorder images.
- Record sequence numbers to file to reduce initialization time.

## v3.4.1

### New Features

- Support previewing helicorder images in frontend.
- Added earthquake event source API of KNDC.

### Bug Fixes

- Fixed channel names in inventory response.

### Refactor

- Cache parsed results instead of crawler response.
- Return nil directly for API endpoints if miniSEED or helicorder service is disabled.

## v3.4.0

### New Features

- Support downloading helicorder images in frontend.
- Plot helicorder image periodically.
- Added event data source of KRADE.

### Bug Fixes

- Fixed parsing errors on data sources of CENC, CWA.
- Fixed malformed serial number in legacy mode.

### Refactor

- Changed the cache data type to any.
- Made some tricks to make TypeScript happy.

### Chore

- Attach station information when exporting miniSEED data.
- Disable captcha input until captcha image is loaded.
- Clean expired miniSEED files every hour.

## v3.3.3

### New Features

- Added non-official event data sources (CWA, JMA, CENC).
- Added AFAD and DOST event data sources.

### Refactor

- Enhanced support for devices without GNSS support.

## v3.3.2

### Bug Fixes

- Handle auto flag properly for event data sources of China.
- Fixed occasional checksum error in legacy mode.

### Refactor

- Use Web Workers to process seismic data.

### Chore

- chore: Update slgo dependency to v0.0.4.

## v3.3.1

### Bug Fixes

- Fixed the timestamp accuracy issue of event data source of JMA.
- Fixed token refresh logic in Main component.

### Refactor

- Insert timestamp before buffering legacy mode packets.

### Chore

- Create a copy of the configuration file when executing make run.
- Updated retention default value to 120s in global configuration.

## v3.3.0

### New Features

- Added multi-user support and permission management.
- Added earthquake event source API of BMKG.
- Display AnyShake Explorer device serial number on home page.

### Bug Fixes

- Fix timezone issue on earthquake event source API of CEA.

### Chore

- Refined the module names in the log.
- Add more detailed description to API documentation.
- Replace table component with MUI in the frontend.
- Use year provided by Cloudflare to fill the timing of earthquake event source of CWA.

## v3.2.5

### New Features

- Added more earthquake event source APIs.

### Bug Fixes

- Completely fixed the sampling rate jitter issue in legacy mode.

### Chore

- Convert device ID to hexadecimal string format.
- Replace SVG icons with Material Design Icons in the frontend.
- Send error message when server returned no earthquake event.

## v3.2.4

### CI/CD Changes

- Merge API docs Makefile into the main Makefile.
- Add support for OpenBSD builds.

### New Features

- Add SQLite support on all architectures.
- Provide i18n support for earthquake event data source.
- Show flags next to earthquake data sources.

## v3.2.3

### CI/CD Changes

- Deprecated `.env` file based versioning in frontend, use `craco.config.js` to generate version info.
- Support Multi-platform Docker image build.
- Build and release more easily with GitHub Actions.
- Some Dockerfile optimizations to reduce image size.

### Bug Fixes

- Fixed time offset in EQZT data source.
- Fixed Windows 7 compatibility issue.

## v3.2.2

### New Features

- Enable mainline data protocol support for AnyShake Explorer without GNSS module.
- Added earthquake event source API support of EQZT.

## v3.2.1

### Breaking Changes

- **Data Protocol**: The AnyShake Explorer mainline data protocol has been updated again. **If you are using AnyShake Explorer implemented by STM32, please rebuild and burn the firmware to the latest version, if you are using AnyShake Explorer implemented by ESP8266, just ignore this message.**

### New Features

- Print log messages from AnyShake Explorer driver.
- Improved the stability of the legacy data protocol.
- Support Windows ARM32 architecture.

### Bug Fixes

- Fix SQLite "out of memory" issue on Windows release build.
- Fix release names in the GitHub Actions workflow.
- Use `time.NewTimer` instead of `time.After` to avoid memory leak.

## v3.2.0

### New Features

- Support custom NTP query retry times and timeout.
- Retry querying NTP server when the first attempt fails.
- Support rotating log files by day or by size.
- Validate the configuration file before starting the application.

### Bug Fixes

- Fixed potential data race issues.
- Replace concurrent-map with haxmap to avoid OOM.
- Fixed build failure on windows/386, linux/mips\* architectures.

## v3.1.1

### New Features

- Support export history waveform as MiniSEED.

### Bug Fixes

- Discard records with different sample rate for SeedLink history.

## v3.1.0

### New Features

- Added support for forwarding raw messages via TCP.
- Re-support for the SeedLink protocol.
- Updated Go version to v1.23.0.
- Updated Gin version to v1.10.0.

## v3.0.5

### New Features

- Update network time at 00:00:00 every day to avoid time drift.

### Bug Fixes

- Alleviated the problem of frequent jitter in sampling rate.
- Fixed the time offset of up to several hours caused by external compensation of timestamp.

## v3.0.4

### Bug Fixes

- Fixed an issue where the timepicker component in the frontend would not update the selected time when the time range was changed.

## v3.0.3

### Bug Fixes

- Fixed an issue on the frontend where the CPU and memory usage percentages were not displayed correctly.
- Resolved a backend issue where the timestamp, latitude, longitude, and elevation values were always 0 when fallback values were expected.

## v3.0.2

### New Features

- Added ability to automatically fix time jitter when using internet NTP server as time source.

### Bug Fixes

- Fixed "insufficient arguments" error when using PostgreSQL as the database backend (see https://github.com/go-gorm/gorm/issues/6832#issuecomment-1946211186).
- Never check for sample rate consistency in MiniSEED and SAC records when in legacy mode.
- Send history buffer only if client requests in WebSocket API to avoid flooding the client.
- Lowered `MINISEED_ALLOWED_JITTER_MS` constant to 2 ms for better jitter tolerance.

## v3.0.1

### Bug Fixes

- Fixed the issue where MiniSEED recording in legacy mode would be interrupted due to sampling rate jitter.

## v3.0.0

### Breaking Changes

- **Data Protocol**: The AnyShake Explorer data protocol has been entirely refactored. **Please rebuild and burn the firmware of AnyShake Explorer to the latest version.**
- **Configuration File**: The configuration file layout has been completely overhauled. The old configuration file format is no longer supported.
- **SeedLink Server**: The SeedLink service has been temporarily removed and will be re-implemented in a future release.
- **API Endpoints**: Some request and response fields have been modified in API v1. Please refer to the built-in Swagger API documentation for details.

### New Features

- Added support for accessing AnyShake Explorer via a serial-to-Ethernet converter.
- Introduced custom channel prefixes (e.g., HH*, SH*, EH\*).
- Added log dumping functionality with multiple output levels.
- Enhanced data processing and storage efficiency.
- Improved the accuracy of reading time from the Internet NTP server.
- Refined component lifecycle management using dependency injection for better module decoupling.
- Implemented an asynchronous message bus to optimize application execution efficiency.
- Established a GraphQL-based routing endpoint in preparation for API v2.
- Dockerized the application for easier and faster deployment.

### Bug Fixes

- Completely resolved the gap issue in MiniSEED records.

---

## v2.12.5

- Fix gaps in MiniSEED records

## v2.12.4

- Update frontend map tile provider to OpenStreetMap

## v2.12.3

- Format frontend code using ESLint and Prettier
- Use `time.Ticker` to collect geophone counts by second

## v2.12.2

- Always use fallback locale if the preferred locale is not available
- Optimize the serial port reading process

## v2.12.1

- Sort earthquake event source API by name in frontend
- Fix intensity calculation issue of CSIS in frontend
- Removal of unused utility functions

## v2.12.0

- Support lifecycle configuration for records in database

## v2.11.10

- Set minimum TLS version to 1.2 for HTTP request utility
- Update frontend dependencies

## v2.11.9

- Show disk free space in banner instead of station UUID

## v2.11.8

- Add earthquake event source API support of CEA and INGV
- Reuse of int32 array encoding and decoding functions
- Specify the minimum TLS version to 1.0 in HTTP client

## v2.11.7

- Add earthquake event source API support of KMA

## v2.11.6

- Ensure that there is only one Websocket connection after reconnecting

## v2.11.5

- Fix a frontend issue that causes event querying to fail

## v2.11.4

- Set non-zero start time when SeedLink DATA command has no extra argument

## v2.11.3

- Response with OK when SeedLink DATA command has no extra argument

## v2.11.2

- Code style improvements again
- Basic implementation of SeedLink DATA command
- Fix frontend issue where the input component does not update its value

## v2.11.1

- Some frontend code style improvements

## v2.11.0

- Using NoSQL database as SeedLink ring buffer backend
- Fix SeedLink command parsing issue which causes some clients to be unable to connect
- Fragmenting SeedLink packets to accommodate higher sampling rates
- Remove redundant `status` fields in `/api/v1/station` response
- Fix timestamp issue in geophone data collecting module

## v2.10.2

- Input component optimization
- Back to limiting waveform query duration to 1 hour

## v2.10.1

- Support download SeisComP3 XML inventory directly from the frontend
- Update swagger docs to include new API endpoints

## v2.10.0

- Update frontend dependencies credits in README
- Fixed the validation error of the datetime picker in the frontend
- New API endpoint `/api/v1/inventory` to get SeisComP3 XML inventory data
- Removed unused configuration fields, change geophone sensitivity unit to `V/m/s`

## v2.9.0

- Frontend refactoring: use functional components and hooks
- Support Butterworth bandpass filter in frontend waveform data processing
- API /api/v1/mseed: use unix timestamp as file modification time response
- Check for remote server error before parsing earthquake event data from SCEA API

## v2.8.1

- Show disk usage of current working directory

## v2.8.0

- Allow setting rate limitation for API endpoints

## v2.7.1

- Update frontend dependencies
- Ensure encoded SeedLink packet length is 512 bytes

## v2.7.0

- Support SeedLink buffer size customization
- Basic implementation of SeedLink buffer file

## v2.6.1

- Fixed a dependency issue in MiniSEED data processing

## v2.6.0

- Simple implementation of SeedLink buffer
- Add PowerShell frontend build script for Windows
- Replace CWB to CWA in earthquake event data source API

## v2.5.5

- Allows querying waveform within 24 hours in JSON format
- Save MiniSEED data by channel to separate files
- Remove support for MIPS64 architecture

## v2.5.4

- Use timestamp from backend for frontend chart

## v2.5.3

- Support channel multi-selection in SeedLink protocol

## v2.5.2

- Fix MiniSEED sample rate calculation error under unstable data link
- Use the timestamp of the first packet as reference time in each MiniSEED record

## v2.5.1

- Some efforts to make SeedLink protocol work properly
- Disable SeedLink by default
- Update README to introduce SeedLink protocol

## v2.5.0

- Basic Go implementation of SeedLink

## v2.4.1

- Skip TLS verification for earthquake event data source API
- Remove SQLite support due to MIPS architecture incompatibility
- Make frontend className conditional rendering logic more predictable
- Correct frontend map anchor point offset

## v2.4.0

- Optimization on CPU usage metrics calculation
- Some changes made to `/api/v1/station` response:
- Add `station` object field, which contains `uuid`, `name`, `station` (string), `network` and `location`
- Move the original `uuid` and `station` string fields to `station` object
- Move current API handlers to `v1` subdirectory to prepare for future API versions
- Regulating MiniSEED file naming rules to `NN.SSSSS.LL.D.yyyy.ddd.mseed`
- Regulating SAC file naming rules to `yyyy.ddd.hh.mm.ss.ffff.NN.SSSSS.LL.CCC.D.sac`
- Move `station`, `network` and `location` fields to `station_settings` in configuration file

## v2.3.1

- Translation optimizations
- Allow collapsing PGA, PGV, intensity data in realtime chart
- Automatically adjusting realtime chart height to fit the screen

## v2.3.0

- Update earthquake event arrival estimation algorithm
- Remove compensation IIR filter
- Change `altitude` field in `station_settings` to `elevation`
- Restart daemon only on-failure
- Add restart delay for daemon
- Follow the SemVer principles
- Update README reference docs
- More backend credits
- Run build workflow on tag creations only

## v2.2.6

- Fixed SAC file waveform lag issue caused by sample rate calculation

## v2.2.5

- Migrating to [anyshake/observer](https://github.com/anyshake/observer)
- Supplement of README, CHANGELOG, build instructions, etc.
- Use templates to standardize ISSUEs and Pull Requests
- Update repository frontend logos

---
