#!/usr/bin/env python3
"""Add comprehensive translation keys to catalog.json and catalog.pl.json"""

import json

# Load existing catalogs
with open('messages/catalog.json', 'r', encoding='utf-8') as f:
    en_catalog = json.load(f)

with open('messages/catalog.pl.json', 'r', encoding='utf-8') as f:
    pl_catalog = json.load(f)

# New translation keys to add - organized by category
new_translations = {
    # Login/Auth
    "login.title": "Login",
    "login.description": "Access only from allowed IP addresses. Password and TOTP code required.",
    "login.email": "E-mail",
    "login.password": "Password",
    "login.submit": "Login",
    "login.documentation": "Documentation",
    "login.changelog": "Changelog",
    
    "mfa.title": "Two-Factor Authentication",
    "mfa.description": "Enter the 6-digit code from your authenticator app.",
    "mfa.code_label": "TOTP Code",
    "mfa.recovery_label": "Recovery Code",
    "mfa.no_access_link": "Don't have access to the app? Use recovery code",
    "mfa.submit": "Verify",
    "mfa.setup_title": "Enable Two-Factor Authentication",
    "mfa.setup_description": "Scan the QR code with your authenticator app, then enter the 6-digit code.",
    "mfa.enable_button": "Enable TOTP",
    "mfa.recovery_codes_title": "Recovery Codes",
    "mfa.recovery_codes_description": "Save these codes in a safe place. Each code can be used once.",
    "mfa.recovery_codes_done": "I saved the codes — continue",
    
    "password_change.title": "Change Password",
    "password_change.forced_description": "You must change your one-time password.",
    "password_change.current_label": "Current Password",
    "password_change.new_label": "New Password",
    "password_change.confirm_label": "Confirm New Password",
    "password_change.requirements": "Min. 12 characters and 3 of 4 groups: lowercase, uppercase, digits, special chars.",
    "password_change.submit": "Change Password",
    
    # Navigation
    "nav.admin_center": "AdminCenter",
    "nav.dashboard": "Dashboard",
    "nav.network": "Network",
    "nav.network_maps": "User Maps",
    "nav.duplicates": "Duplicates",
    "nav.syslog": "Syslog",
    "nav.snmp_traps": "SNMP Traps",
    "nav.port_maps": "Port Maps",
    "nav.netflow": "NetFlow",
    "nav.uptime_report": "Uptime Report",
    "nav.mib_browser": "MIB Browser",
    "nav.snmpv3": "SNMP v3",
    "nav.inventory": "Inventory",
    "nav.computers": "Computers",
    "nav.licenses": "Licenses",
    "nav.distribution": "Distribution",
    "nav.winget": "WinGet",
    "nav.updates": "Updates",
    "nav.assets": "Assets",
    "nav.asset_graph": "Asset Graph",
    "nav.offline_scanner": "Offline Scanner",
    "nav.helpdesk": "HelpDesk",
    "nav.tickets": "Tickets",
    "nav.sla": "SLA",
    "nav.categories": "Categories",
    "nav.custom_fields": "Custom Fields",
    "nav.substitutions": "Substitutions",
    "nav.kb": "Knowledge Base",
    "nav.approval_workflows": "Approval Workflows",
    "nav.chat": "Chat",
    "nav.mail": "Mail",
    "nav.whistleblower": "Whistleblower",
    "nav.alerting": "Alerting",
    "nav.security_events": "Security Events",
    "nav.notifications": "Notifications",
    "nav.reports": "Reports",
    "nav.backup": "Backup",
    "nav.nakivo": "Nakivo",
    "nav.platform": "Platform",
    "nav.agents": "Agents",
    "nav.scripts": "Scripts",
    "nav.agent_profiles": "Agent Profiles",
    "nav.compliance": "Compliance",
    "nav.mobile": "Mobile",
    "nav.about": "About",
    "nav.product": "Product",
    
    # Common UI
    "common.loading": "Loading...",
    "common.loading_panel": "Loading panel...",
    "common.no_script": "Panel requires JavaScript enabled.",
    "common.ok": "OK",
    "common.error": "Error",
    "common.not_found": "Not found",
    "common.bad_request": "Bad request",
    "common.unauthorized": "Unauthorized",
    "common.forbidden": "Forbidden",
    "common.internal_error": "Internal server error",
    "common.rate_limited": "Rate limited",
    "common.body_too_large": "Request body too large",
    
    # Modal
    "modal.cancel": "Cancel",
    "modal.confirm": "Confirm",
    
    # Language
    "lang.selector_label": "Language",
    
    # Time
    "time.just_now": "Just now",
    "time.minutes_ago": "{{.Count}} minutes ago",
    "time.hours_ago": "{{.Count}} hours ago",
    "time.days_ago": "{{.Count}} days ago",
    
    # Pagination
    "pagination.page": "Page {{.Current}} of {{.Total}}",
    "pagination.showing": "Showing {{.From}} to {{.To}} of {{.Total}} entries",
    
    # Status
    "status.online": "Online",
    "status.offline": "Offline",
    "status.warning": "Warning",
    "status.critical": "Critical",
    "status.unknown": "Unknown",
    
    # Role
    "role.admin": "Administrator",
    "role.operator": "Operator",
    "role.viewer": "Viewer",
    "role.client": "Client",
    
    # Bool
    "bool.yes": "Yes",
    "bool.no": "No",
    "bool.enabled": "Enabled",
    "bool.disabled": "Disabled",
    
    # Auth
    "auth.login_failed": "Invalid email or password",
    "auth.mfa_required": "Two-factor authentication required",
    "auth.mfa_invalid_code": "Invalid TOTP code",
    "auth.mfa_invalid_recovery": "Invalid recovery code",
    "auth.session_expired": "Session expired, please log in again",
    "auth.csrf_invalid": "Invalid CSRF token",
    "auth.password_too_short": "Password must be at least 12 characters",
    "auth.password_changed": "Password changed successfully",
    "auth.logged_out": "Logged out successfully",
    "auth.access_denied": "Access Denied",
    "auth.access_blocked": "Access blocked.",
    "auth.finish_login": "Complete login.",
    "auth.cannot_connect": "Cannot connect to server.",
    
    # Authz
    "authz.insufficient_role": "Insufficient permissions",
    "authz.admin_required": "Administrator access required",
    "authz.operator_required": "Operator access required",
    "authz.tenant_mismatch": "Access denied: tenant mismatch",
    
    # Agents
    "agents.not_found": "Agent not found",
    "agents.already_enrolled": "Agent already enrolled",
    "agents.enrollment_failed": "Agent enrollment failed",
    "agents.revoked": "Agent revoked",
    "agents.deleted": "Agent deleted",
    "agents.offline": "Agent is offline",
    "agents.update_failed": "Agent update failed",
    "agents.branch_assigned": "Agent branch assigned",
    
    # Clients
    "clients.not_found": "Client not found",
    "clients.created": "Client created successfully",
    "clients.updated": "Client updated successfully",
    "clients.deleted": "Client deleted",
    "clients.license_assigned": "Product license assigned",
    
    # Network
    "network.site_not_found": "Network site not found",
    "network.device_not_found": "Network device not found",
    "network.map_not_found": "Network map not found",
    "network.check_failed": "Network check failed",
    "network.snmp_cred_not_found": "SNMPv3 credentials not found",
    
    # Helpdesk
    "helpdesk.ticket_not_found": "Ticket not found",
    "helpdesk.category_not_found": "Category not found",
    "helpdesk.kb_not_found": "Knowledge base article not found",
    "helpdesk.sla_not_found": "SLA not found",
    "helpdesk.ticket_created": "Ticket created successfully",
    "helpdesk.ticket_updated": "Ticket updated successfully",
    "helpdesk.ticket_closed": "Ticket closed",
    
    # Assets
    "assets.not_found": "Asset not found",
    "assets.created": "Asset created successfully",
    "assets.updated": "Asset updated successfully",
    "assets.deleted": "Asset deleted",
    "assets.import_failed": "Asset import failed",
    
    # Dataguard
    "dataguard.policy_not_found": "DataGuard policy not found",
    "dataguard.acl_not_found": "DataGuard ACL not found",
    "dataguard.usb_blocked": "USB device blocked by policy",
    "dataguard.file_blocked": "File operation blocked by policy",
    
    # Activity
    "activity.policy_not_found": "Activity policy not found",
    "activity.block_created": "Activity block created",
    "activity.violation_detected": "Activity violation detected",
    
    # Updates
    "updates.plan_not_found": "Update plan not found",
    "updates.scan_failed": "Update scan failed",
    "updates.install_failed": "Update installation failed",
    
    # Reports
    "reports.not_found": "Report not found",
    "reports.generation_failed": "Report generation failed",
    
    # Notifications
    "notifications.channel_not_found": "Notification channel not found",
    "notifications.test_failed": "Notification test failed",
    "notifications.test_sent": "Test notification sent",
    
    # Audit
    "audit.export_failed": "Audit export failed",
    "audit.verify_failed": "Audit verification failed",
    
    # System
    "system.backup_failed": "Backup failed",
    "system.restore_failed": "Restore failed",
    "system.maintenance_mode": "System is in maintenance mode",
    
    # Remote
    "remote.session_not_found": "Remote session not found",
    "remote.connection_failed": "Remote connection failed",
    "remote.permission_denied": "Remote access permission denied",
    
    # Mobile
    "mobile.device_not_found": "Mobile device not found",
    "mobile.enrollment_failed": "Mobile enrollment failed",
    "mobile.command_failed": "Mobile command failed",
    
    # Whistleblower
    "whistleblower.report_submitted": "Report submitted successfully",
    "whistleblower.policy_not_found": "Whistleblower policy not found",
    
    # Compliance
    "compliance.notice_not_found": "Compliance notice not found",
    "compliance.pdf_generation_failed": "PDF generation failed",
    
    # Settings
    "settings.saved": "Settings saved successfully",
    "settings.smtp_test_sent": "SMTP test email sent",
    "settings.smtp_test_failed": "SMTP test failed",
    "settings.ip_allowlist_updated": "IP allowlist updated",
    
    # Validation
    "validation.required_field": "This field is required",
    "validation.invalid_email": "Invalid email address",
    "validation.invalid_uuid": "Invalid UUID format",
    "validation.invalid_ip": "Invalid IP address or CIDR",
    "validation.invalid_cidr": "Invalid CIDR notation",
    "validation.duplicate_entry": "Duplicate entry",
    "validation.reference_not_found": "Referenced object not found",
}

# Polish translations
pl_translations = {
    "login.title": "Logowanie",
    "login.description": "Dostęp wyłącznie z adresów na liście dozwolonych. Wymagane hasło i kod TOTP.",
    "login.email": "E-mail",
    "login.password": "Hasło",
    "login.submit": "Zaloguj",
    "login.documentation": "Dokumentacja",
    "login.changelog": "Changelog",
    
    "mfa.title": "Weryfikacja dwuetapowa",
    "mfa.description": "Wpisz 6-cyfrowy kod z aplikacji uwierzytelniającej.",
    "mfa.code_label": "Kod TOTP",
    "mfa.recovery_label": "Kod zapasowy",
    "mfa.no_access_link": "Nie masz dostępu do aplikacji? Użyj kodu zapasowego",
    "mfa.submit": "Potwierdź",
    "mfa.setup_title": "Włącz uwierzytelnianie dwuetapowe",
    "mfa.setup_description": "Zeskanuj kod QR aplikacją uwierzytelniającą, a następnie wpisz 6-cyfrowy kod.",
    "mfa.enable_button": "Włącz TOTP",
    "mfa.recovery_codes_title": "Kody zapasowe",
    "mfa.recovery_codes_description": "Zapisz te kody w bezpiecznym miejscu. Każdy kod można użyć raz.",
    "mfa.recovery_codes_done": "Zapisałem kody — dalej",
    
    "password_change.title": "Zmiana hasła",
    "password_change.forced_description": "Musisz zmienić hasło jednorazowe.",
    "password_change.current_label": "Obecne hasło",
    "password_change.new_label": "Nowe hasło",
    "password_change.confirm_label": "Powtórz nowe hasło",
    "password_change.requirements": "Min. 12 znaków i 3 z 4 grup: małe, wielkie litery, cyfry, znaki specjalne.",
    "password_change.submit": "Zmień hasło",
    
    "nav.admin_center": "AdminCenter",
    "nav.dashboard": "Przegląd",
    "nav.network": "Network",
    "nav.network_maps": "Mapy użytkownika",
    "nav.duplicates": "Duplikaty",
    "nav.syslog": "Syslog",
    "nav.snmp_traps": "SNMP traps",
    "nav.port_maps": "Port mapping",
    "nav.netflow": "NetFlow",
    "nav.uptime_report": "Raport dostępności",
    "nav.mib_browser": "MIB browser",
    "nav.snmpv3": "SNMP v3",
    "nav.inventory": "Inventory",
    "nav.computers": "Computers",
    "nav.licenses": "Licencje",
    "nav.distribution": "Dystrybucja",
    "nav.winget": "WinGet",
    "nav.updates": "Aktualizacje",
    "nav.assets": "Zasoby (Assets)",
    "nav.asset_graph": "Graf relacji CMDB",
    "nav.offline_scanner": "Skaner offline",
    "nav.helpdesk": "HelpDesk",
    "nav.tickets": "Tickety",
    "nav.sla": "SLA",
    "nav.categories": "Kategorie",
    "nav.custom_fields": "Pola własne",
    "nav.substitutions": "Zastępstwa",
    "nav.kb": "Baza wiedzy",
    "nav.approval_workflows": "Ścieżki zatwierdzeń",
    "nav.chat": "Chat",
    "nav.mail": "Poczta",
    "nav.whistleblower": "Sygnalista",
    "nav.alerting": "Alarmowanie",
    "nav.security_events": "Zdarzenia",
    "nav.notifications": "Powiadomienia",
    "nav.reports": "Raporty",
    "nav.backup": "Backup",
    "nav.nakivo": "Nakivo",
    "nav.platform": "Platforma",
    "nav.agents": "Agenci",
    "nav.scripts": "Skrypty",
    "nav.agent_profiles": "Profile agentów",
    "nav.compliance": "Regulacje",
    "nav.mobile": "Mobile",
    "nav.about": "O programie",
    "nav.product": "O produkcie",
    
    "common.loading": "Ładowanie...",
    "common.loading_panel": "Ładowanie panelu…",
    "common.no_script": "Panel wymaga włączonej obsługi JavaScript.",
    "common.ok": "OK",
    "common.error": "Błąd",
    "common.not_found": "Nie znaleziono",
    "common.bad_request": "Nieprawidłowe żądanie",
    "common.unauthorized": "Nieautoryzowany",
    "common.forbidden": "Dostęp zabroniony",
    "common.internal_error": "Wewnętrzny błąd serwera",
    "common.rate_limited": "Zbyt wiele żądań",
    "common.body_too_large": "Zbyt duże żądanie",
    
    "modal.cancel": "Anuluj",
    "modal.confirm": "Potwierdź",
    
    "lang.selector_label": "Język",
    
    "time.just_now": "Przed chwilą",
    "time.minutes_ago": "{{count}} min temu",
    "time.hours_ago": "{{count}} h temu",
    "time.days_ago": "{{count}} dni temu",
    
    "pagination.page": "Strona {{current}} z {{total}}",
    "pagination.showing": "Wyświetlano {{from}}–{{to}} z {{total}} wpisów",
    
    "status.online": "Online",
    "status.offline": "Offline",
    "status.warning": "Ostrzeżenie",
    "status.critical": "Krytyczny",
    "status.unknown": "Nieznany",
    
    "role.admin": "Administrator",
    "role.operator": "Operator",
    "role.viewer": "Podglądacz",
    "role.client": "Klient",
    
    "bool.yes": "Tak",
    "bool.no": "Nie",
    "bool.enabled": "Włączone",
    "bool.disabled": "Wyłączone",
    
    "auth.login_failed": "Nieprawidłowy e-mail lub hasło",
    "auth.mfa_required": "Wymagane uwierzytelnianie dwuskładnikowe",
    "auth.mfa_invalid_code": "Nieprawidłowy kod TOTP",
    "auth.mfa_invalid_recovery": "Nieprawidłowy kod zapasowy",
    "auth.session_expired": "Sesja wygasła, zaloguj się ponownie",
    "auth.csrf_invalid": "Nieprawidłowy token CSRF",
    "auth.password_too_short": "Hasło musi mieć co najmniej 12 znaków",
    "auth.password_changed": "Hasło zmienione pomyślnie",
    "auth.logged_out": "Wylogowano pomyślnie",
    "auth.access_denied": "Brak dostępu",
    "auth.access_blocked": "Dostęp zablokowany.",
    "auth.finish_login": "Dokończ logowanie.",
    "auth.cannot_connect": "Nie można połączyć się z serwerem.",
    
    "authz.insufficient_role": "Niewystarczające uprawnienia",
    "authz.admin_required": "Wymagany dostęp administratora",
    "authz.operator_required": "Wymagany dostęp operatora",
    "authz.tenant_mismatch": "Dostęp zabroniony: niezgodność dzierżawy",
    
    "agents.not_found": "Agent nie znaleziony",
    "agents.already_enrolled": "Agent już zapisany",
    "agents.enrollment_failed": "Zapisanie agenta nie powiodło się",
    "agents.revoked": "Agent odwołany",
    "agents.deleted": "Agent usunięty",
    "agents.offline": "Agent jest offline",
    "agents.update_failed": "Aktualizacja agenta nie powiodła się",
    "agents.branch_assigned": "Przypisano gałąź agenta",
    
    "clients.not_found": "Klient nie znaleziony",
    "clients.created": "Klient utworzony pomyślnie",
    "clients.updated": "Klient zaktualizowany pomyślnie",
    "clients.deleted": "Klient usunięty",
    "clients.license_assigned": "Przypisano licencję produktu",
    
    "network.site_not_found": "Lokalizacja sieciowa nie znaleziona",
    "network.device_not_found": "Urządzenie sieciowe nie znalezione",
    "network.map_not_found": "Mapa sieci nie znaleziona",
    "network.check_failed": "Sprawdzenie sieciowe nie powiodło się",
    "network.snmp_cred_not_found": "Dane uwierzytelniające SNMPv3 nie znalezione",
    
    "helpdesk.ticket_not_found": "Zgłoszenie nie znalezione",
    "helpdesk.category_not_found": "Kategoria nie znaleziona",
    "helpdesk.kb_not_found": "Artykuł bazy wiedzy nie znaleziony",
    "helpdesk.sla_not_found": "SLA nie znalezione",
    "helpdesk.ticket_created": "Zgłoszenie utworzone pomyślnie",
    "helpdesk.ticket_updated": "Zgłoszenie zaktualizowane pomyślnie",
    "helpdesk.ticket_closed": "Zgłoszenie zamknięte",
    
    "assets.not_found": "Aktywo nie znalezione",
    "assets.created": "Aktywo utworzone pomyślnie",
    "assets.updated": "Aktywo zaktualizowane pomyślnie",
    "assets.deleted": "Aktywo usunięte",
    "assets.import_failed": "Import aktywów nie powiódł się",
    
    "dataguard.policy_not_found": "Polityka DataGuard nie znaleziona",
    "dataguard.acl_not_found": "ACL DataGuard nie znalezione",
    "dataguard.usb_blocked": "Urządzenie USB zablokowane przez politykę",
    "dataguard.file_blocked": "Operacja na pliku zablokowana przez politykę",
    
    "activity.policy_not_found": "Polityka aktywności nie znaleziona",
    "activity.block_created": "Blokada aktywności utworzona",
    "activity.violation_detected": "Wykryto naruszenie aktywności",
    
    "updates.plan_not_found": "Plan aktualizacji nie znaleziony",
    "updates.scan_failed": "Skanowanie aktualizacji nie powiodło się",
    "updates.install_failed": "Instalacja aktualizacji nie powiodła się",
    
    "reports.not_found": "Raport nie znaleziony",
    "reports.generation_failed": "Generowanie raportu nie powiodło się",
    
    "notifications.channel_not_found": "Kanał powiadomień nie znaleziony",
    "notifications.test_failed": "Test powiadomienia nie powiódł się",
    "notifications.test_sent": "Testowe powiadomienie wysłane",
    
    "audit.export_failed": "Eksport audytu nie powiódł się",
    "audit.verify_failed": "Weryfikacja audytu nie powiodła się",
    
    "system.backup_failed": "Kopia zapasowa nie powiodła się",
    "system.restore_failed": "Przywracanie nie powiodło się",
    "system.maintenance_mode": "System w trybie serwisowym",
    
    "remote.session_not_found": "Sesja zdalna nie znaleziona",
    "remote.connection_failed": "Połączenie zdalne nie powiodło się",
    "remote.permission_denied": "Odmowa dostępu do pulpitu zdalnego",
    
    "mobile.device_not_found": "Urządzenie mobilne nie znalezione",
    "mobile.enrollment_failed": "Zapisywanie urządzenia mobilnego nie powiodło się",
    "mobile.command_failed": "Polecenie mobilne nie powiodło się",
    
    "whistleblower.report_submitted": "Zgłoszenie przesłane pomyślnie",
    "whistleblower.policy_not_found": "Polityka sygnalisty nie znaleziona",
    
    "compliance.notice_not_found": "Powiadomienie o zgodności nie znalezione",
    "compliance.pdf_generation_failed": "Generowanie PDF nie powiodło się",
    
    "settings.saved": "Ustawienia zapisane pomyślnie",
    "settings.smtp_test_sent": "Testowy e-mail SMTP wysłany",
    "settings.smtp_test_failed": "Test SMTP nie powiódł się",
    "settings.ip_allowlist_updated": "Lista dozwolonych IP zaktualizowana",
    
    "validation.required_field": "To pole jest wymagane",
    "validation.invalid_email": "Nieprawidłowy adres e-mail",
    "validation.invalid_uuid": "Nieprawidłowy format UUID",
    "validation.invalid_ip": "Nieprawidłowy adres IP lub CIDR",
    "validation.invalid_cidr": "Nieprawidłowa notacja CIDR",
    "validation.duplicate_entry": "Powielony wpis",
    "validation.reference_not_found": "Obiekt referencyjny nie znaleziony",
}

# Flatten existing catalogs for comparison
def flatten(cat, prefix=""):
    result = {}
    for k, v in cat.items():
        key = prefix + k
        if isinstance(v, dict):
            result.update(flatten(v, key + "."))
        else:
            result[key] = v
    return result

# Now add new keys to the nested structure
def add_to_nested(cat, key, value):
    parts = key.split('.')
    current = cat
    for part in parts[:-1]:
        if part not in current:
            current[part] = {}
        current = current[part]
    current[parts[-1]] = value

# Add new translations
for key, value in new_translations.items():
    # Check if already exists
    parts = key.split('.')
    current = en_catalog
    exists = True
    for part in parts:
        if part not in current:
            exists = False
            break
        current = current[part]
    if not exists:
        add_to_nested(en_catalog, key, value)

for key, value in pl_translations.items():
    parts = key.split('.')
    current = pl_catalog
    exists = True
    for part in parts:
        if part not in current:
            exists = False
            break
        current = current[part]
    if not exists:
        add_to_nested(pl_catalog, key, value)

# Write updated catalogs
with open('messages/catalog.json', 'w', encoding='utf-8') as f:
    json.dump(en_catalog, f, ensure_ascii=False, indent=2)

with open('messages/catalog.pl.json', 'w', encoding='utf-8') as f:
    json.dump(pl_catalog, f, ensure_ascii=False, indent=2)

print("Updated catalog.json and catalog.pl.json with new translation keys")