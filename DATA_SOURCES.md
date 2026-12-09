# Hardware Catalog Data Sources & Governance

TeraX bundles an initial hardware technical specification catalog (`server_go/migrations/seeds/*.json.zst`, `server_go/migrations/mysql/003_terax_seed_init.sql`, and lossless Zstandard enrichment patches in `server_data/enrichment/*.json.zst`) covering ~39,300+ hardware entries across 18 categories (CPUs, GPUs, Mobile SoCs, Motherboards, RAM, SSD/HDD, PSUs, Cases, Coolers, Monitors, Laptops/Handhelds/Phones, and Expansion Cards).

## Data Scope & Nature

- **Factual Technical Parameters Only**: The catalog records objective engineering and compatibility specifications (e.g., process node, core counts, bus width, VRAM capacity, clock speeds, TDP, dimensions, socket/slot compatibility, reference launch MSRP, and standardized benchmark scores) normalized into TeraX's `CanonicalHardwareIR` (`Prototype + Delta Override`) schema.
- **No Proprietary Images or Editorial Articles**: No copyrighted product photography, marketing copy, or editorial review articles are bundled inside the Git repository.
- **Provenance Tracking**: Where enrichment patches supplement specifications or benchmark scores, source labels and metadata are preserved in `raw_extras.enrichment_provenance` and benchmark `source` fields rather than obscured.

## Reference Sources & Community Ecosystem

Technical specifications and benchmark baselines are compiled and cross-verified from:

1. **Manufacturer Official Datasheets & Specifications**: AMD, Intel, NVIDIA, Apple, Qualcomm, MediaTek, Samsung, SK hynix, Micron, ASUS, MSI, Gigabyte, ASRock, Western Digital, Seagate, Crucial, Kingston, Seasonic, Noctua, Dell, LG, and other hardware vendors.
2. **Public Community Hardware Databases & Standards**:
   - PCI ID / USB ID registries and JEDEC / PCI-SIG / VESA public standards.
   - Public community-curated hardware catalogs and open benchmark aggregations (e.g., OpenBenchmarking, community PCPartPicker-compatible spec tables, Geekbench / Cinebench / 3DMark public reference medians).
3. **Community Mod & Verification Knowledge**: Publicly documented engineering-sample, mobile-to-desktop interposer, and VRAM-modded card profiles (`terax_mod_profile`), plus vendor serial-number date-code decoding rules (`terax_sn_rule`).

## Accuracy, Corrections & Takedown Policy

Hardware specifications evolve and third-party vendor sheets occasionally contain errata:

- **Submitting Corrections**: Open an issue or pull request with the affected product `slug`, field name, corrected value, and a link to an official datasheet or verifiable test source.
- **Attribution or Removal Requests**: If you are a data maintainer, benchmark publisher, or rights holder who believes specific attribution should be updated or specific records should be revised or removed, please open an issue or contact the repository maintainers privately (see `SECURITY.md`). Valid requests will be processed promptly in both the seed bundles and enrichment archives.

## Trademark Disclaimer

All hardware brand names, product names, chip codenames, and benchmark suite names mentioned in the catalog are the property of their respective trademark owners and are used solely for factual identification and hardware compatibility analysis. TeraX is an independent open-source project and is not affiliated with or endorsed by any hardware vendor.
