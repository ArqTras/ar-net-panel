#!/usr/bin/env python3
"""Update Go backend to use writeErrI18n with message keys."""

import re
import os

# Mapping of Polish error messages to i18n keys
error_mapping = {
    # Common
    "Nie znaleziono.": "common.not_found",
    "Nieprawidłowe żądanie.": "common.bad_request",
    "Zbyt duże żądanie.": "common.body_too_large",
    "Zbyt wiele żądań. Spróbuj za chwilę.": "common.rate_limited",
    "Błąd wewnętrzny serwera.": "common.internal_error",
    "Nieautoryzowany": "common.unauthorized",
    "Dostęp zabroniony": "common.forbidden",
    "Błąd": "common.error",
    
    # Auth
    "Nieprawidłowy e-mail lub hasło": "auth.login_failed",
    "Wymagane uwierzytelnianie dwuskładnikowe": "auth.mfa_required",
    "Nieprawidłowy kod TOTP": "auth.mfa_invalid_code",
    "Nieprawidłowy kod zapasowy": "auth.mfa_invalid_recovery",
    "Sesja wygasła, zaloguj się ponownie": "auth.session_expired",
    "Nieprawidłowy token CSRF": "auth.csrf_invalid",
    "Hasło musi mieć co najmniej 12 znaków": "auth.password_too_short",
    "Nieprawidłowy token": "auth.invalid_token",
    
    # Authz
    "Niewystarczające uprawnienia": "authz.insufficient_role",
    "Wymagany dostęp administratora": "authz.admin_required",
    "Wymagany dostęp operatora": "authz.operator_required",
    "Dostęp zabroniony: niezgodność dzierżawy": "authz.tenant_mismatch",
    
    # Agents
    "Agent nie znaleziony": "agents.not_found",
    "Agent już zapisany": "agents.already_enrolled",
    "Zapisanie agenta nie powiodło się": "agents.enrollment_failed",
    "Agent odwołany": "agents.revoked",
    "Agent usunięty": "agents.deleted",
    "Agent jest offline": "agents.offline",
    "Aktualizacja agenta nie powiodła się": "agents.update_failed",
    "Przypisano gałąź agenta": "agents.branch_assigned",
    
    # Clients
    "Klient nie znaleziony": "clients.not_found",
    "Klient utworzony pomyślnie": "clients.created",
    "Klient zaktualizowany pomyślnie": "clients.updated",
    "Klient usunięty": "clients.deleted",
    "Przypisano licencję produktu": "clients.license_assigned",
    
    # Network
    "Lokalizacja sieciowa nie znaleziona": "network.site_not_found",
    "Urządzenie sieciowe nie znalezione": "network.device_not_found",
    "Mapa sieci nie znaleziona": "network.map_not_found",
    "Sprawdzenie sieciowe nie powiodło się": "network.check_failed",
    "Dane uwierzytelniające SNMPv3 nie znalezione": "network.snmp_cred_not_found",
    "source_ip musi być prawidłowym adresem IPv4/IPv6.": "network.bad_source_ip",
    
    # Helpdesk
    "Zgłoszenie nie znalezione": "helpdesk.ticket_not_found",
    "Kategoria nie znaleziona": "helpdesk.category_not_found",
    "Artykuł bazy wiedzy nie znaleziony": "helpdesk.kb_not_found",
    "SLA nie znalezione": "helpdesk.sla_not_found",
    "Zgłoszenie utworzone pomyślnie": "helpdesk.ticket_created",
    "Zgłoszenie zaktualizowane pomyślnie": "helpdesk.ticket_updated",
    "Zgłoszenie zamknięte": "helpdesk.ticket_closed",
    "Treść zgłoszenia jest wymagana.": "helpdesk.body_required",
    "Nieprawidłowy identyfikator zasobu.": "helpdesk.bad_asset",
    "max 50 zasobów naraz": "helpdesk.too_many_assets",
    "Nieobsługiwany typ relacji.": "helpdesk.bad_relation_type",
    "Nie można powiązać zasobu z samym sobą.": "helpdesk.self_relation",
    "Nieprawidłowy identyfikator zasobu docelowego.": "helpdesk.bad_target_asset",
    "Nieprawidłowy identyfikator użytkownika.": "helpdesk.bad_user",
    "Nieprawidłowy identyfikator licencji.": "helpdesk.bad_license",
    "Nieprawidłowy identyfikator zasobu źródłowego.": "helpdesk.bad_source_asset",
    "Nie znaleziono zasobu źródłowego.": "helpdesk.source_asset_not_found",
    "Nie znaleziono zgłoszenia.": "helpdesk.ticket_not_found",
    "Nieprawidłowy identyfikator zatwierdzającego.": "helpdesk.bad_approver",
    "decision: approved|rejected": "helpdesk.bad_decision",
    "user_id and substitute_user_id required": "helpdesk.bad_substitution",
    "Nie znaleziono.": "helpdesk.not_found",
    "Nie znaleziono kategorii.": "helpdesk.category_not_found",
    "Nie znaleziono SLA.": "helpdesk.sla_not_found",
    "Nie znaleziono artykułu.": "helpdesk.kb_not_found",
    "Nie znaleziono komunikatu.": "helpdesk.message_not_found",
    "Nie znaleziono ścieżki zatwierdzeń.": "helpdesk.approval_workflow_not_found",
    "Nie znaleziono wątku czatu.": "helpdesk.chat_thread_not_found",
    "Nie znaleziono skrzynki poczty.": "helpdesk.mailbox_not_found",
    
    # Assets
    "Aktywo nie znalezione": "assets.not_found",
    "Aktywo utworzone pomyślnie": "assets.created",
    "Aktywo zaktualizowane pomyślnie": "assets.updated",
    "Aktywo usunięte": "assets.deleted",
    "Import aktywów nie powiódł się": "assets.import_failed",
    "Nieprawidłowy identyfikator zasobu.": "assets.bad_asset",
    "Nieprawidłowy typ aktywa.": "assets.bad_type",
    "Nieprawidłowy identyfikator zasobu docelowego.": "assets.bad_target_asset",
    "Nie znaleziono zasobu.": "assets.not_found",
    "Nie znaleziono relacji.": "assets.relation_not_found",
    "Nie można powiązać zasobu z samym sobą.": "assets.self_relation",
    
    # Dataguard
    "Polityka DataGuard nie znaleziona": "dataguard.policy_not_found",
    "ACL DataGuard nie znalezione": "dataguard.acl_not_found",
    "Urządzenie USB zablokowane przez politykę": "dataguard.usb_blocked",
    "Operacja na pliku zablokowana przez politykę": "dataguard.file_blocked",
    "Nieprawidłowy identyfikator polityki.": "dataguard.bad_policy",
    "Nieprawidłowy identyfikator ACL.": "dataguard.bad_acl",
    "Nieprawidłowy identyfikator urządzenia.": "dataguard.bad_device",
    
    # Activity
    "Polityka aktywności nie znaleziona": "activity.policy_not_found",
    "Blokada aktywności utworzona": "activity.block_created",
    "Wykryto naruszenie aktywności": "activity.violation_detected",
    "Nieprawidłowy identyfikator polityki.": "activity.bad_policy",
    
    # Updates
    "Plan aktualizacji nie znaleziony": "updates.plan_not_found",
    "Skanowanie aktualizacji nie powiodło się": "updates.scan_failed",
    "Instalacja aktualizacji nie powiodła się": "updates.install_failed",
    "Nieprawidłowy identyfikator planu.": "updates.bad_plan",
    "Nieprawidłowy harmonogram.": "updates.bad_schedule",
    
    # Reports
    "Raport nie znaleziony": "reports.not_found",
    "Generowanie raportu nie powiodło się": "reports.generation_failed",
    "Nieprawidłowy identyfikator raportu.": "reports.bad_report",
    
    # Notifications
    "Kanał powiadomień nie znaleziony": "notifications.channel_not_found",
    "Test powiadomienia nie powiódł się": "notifications.test_failed",
    "Testowe powiadomienie wysłane": "notifications.test_sent",
    "Nieprawidłowy identyfikator kanału.": "notifications.bad_channel",
    
    # Audit
    "Eksport audytu nie powiódł się": "audit.export_failed",
    "Weryfikacja audytu nie powiodła się": "audit.verify_failed",
    
    # System
    "Kopia zapasowa nie powiodła się": "system.backup_failed",
    "Przywracanie nie powiodło się": "system.restore_failed",
    "System w trybie serwisowym": "system.maintenance_mode",
    
    # Remote
    "Sesja zdalna nie znaleziona": "remote.session_not_found",
    "Połączenie zdalne nie powiodło się": "remote.connection_failed",
    "Odmowa dostępu do pulpitu zdalnego": "remote.permission_denied",
    "Nieprawidłowy identyfikator sesji.": "remote.bad_session",
    "Sesja nie jest aktywna.": "remote.session_not_active",
    "Blokada lokalnego inputu wymaga sesji z kontrolą (nie view-only).": "remote.view_only_block",
    "Nie udało się odczytać pliku (max 256 MiB).": "remote.file_too_large",
    "Pole 'file' jest wymagane.": "remote.file_required",
    "Nieprawidłowa nazwa pliku.": "remote.bad_filename",
    "Plik przekracza limit 256 MiB.": "remote.file_exceeds_limit",
    "Podaj ścieżkę pliku na hoście (bez '..').": "remote.bad_path",
    "Plik jeszcze niedostępny (status: ": "remote.file_not_ready",
    "Plik usunięty z dysku panelu.": "remote.missing_file",
    
    # Mobile
    "Urządzenie mobilne nie znalezione": "mobile.device_not_found",
    "Zapisywanie urządzenia mobilnego nie powiodło się": "mobile.enrollment_failed",
    "Polecenie mobilne nie powiodło się": "mobile.command_failed",
    "Nieprawidłowy identyfikator urządzenia.": "mobile.bad_device",
    "Nieprawidłowy identyfikator komendy.": "mobile.bad_command",
    
    # Whistleblower
    "Zgłoszenie przesłane pomyślnie": "whistleblower.report_submitted",
    "Polityka sygnalisty nie znaleziona": "whistleblower.policy_not_found",
    "Nieprawidłowy identyfikator zgłoszenia.": "whistleblower.bad_report",
    
    # Compliance
    "Powiadomienie o zgodności nie znalezione": "compliance.notice_not_found",
    "Generowanie PDF nie powiodło się": "compliance.pdf_generation_failed",
    
    # Settings
    "Ustawienia zapisane pomyślnie": "settings.saved",
    "Testowy e-mail SMTP wysłany": "settings.smtp_test_sent",
    "Test SMTP nie powiódł się": "settings.smtp_test_failed",
    "Lista dozwolonych IP zaktualizowana": "settings.ip_allowlist_updated",
    "Zakres musi być 'panel' lub 'agent'.": "settings.bad_scope",
    "Opis może mieć maksymalnie 200 znaków.": "settings.bad_description",
    "Usunięcie tego wpisu odcięłoby Twój bieżący adres IP": "settings.would_lock_out",
    "Nieprawidłowy adres e-mail.": "settings.bad_email",
    "Nieprawidłowa rola.": "settings.bad_role",
    "Nazwa jest za długa.": "settings.bad_name",
    "Nieprawidłowy oddział.": "settings.bad_branch",
    "Oddział nie należy do wybranego klienta.": "settings.branch_not_in_client",
    "Użytkownik o tym adresie już istnieje.": "settings.user_exists",
    "Nie możesz wyłączyć, zresetować MFA ani hasła własnego konta z panelu.": "settings.self_change",
    "Nie znaleziono użytkownika.": "settings.user_not_found",
    "Konto Windows zbyt długie (max 120).": "settings.account_too_long",
    "Nieprawidłowy JSON opcji.": "settings.bad_options_json",
    
    # Validation
    "To pole jest wymagane": "validation.required_field",
    "Nieprawidłowy adres e-mail": "validation.invalid_email",
    "Nieprawidłowy format UUID": "validation.invalid_uuid",
    "Nieprawidłowy adres IP lub CIDR": "validation.invalid_ip",
    "Nieprawidłowa notacja CIDR": "validation.invalid_cidr",
    "Powielony wpis": "validation.duplicate_entry",
    "Obiekt referencyjny nie znaleziony": "validation.reference_not_found",
    "label jest wymagane.": "validation.label_required",
    "Wybierz klienta.": "validation.tenant_required",
    "field_key and label required": "validation.field_key_label_required",
    "field_type: text|number|select|bool|date": "validation.bad_field_type",
    "interval_sec 15–86400": "validation.bad_interval",
    "Profil nie zawiera OID.": "validation.empty_oids",
    "dest_path jest wymagane.": "validation.dest_path_required",
    "Podaj url lub source_path.": "validation.source_required",
    "package_id wymagane (np. Microsoft.VisualStudioCode).": "validation.package_id_required",
    "barcode wymagane.": "validation.barcode_required",
    "Wybierz klienta.": "validation.tenant_required",
    "name required": "validation.name_required",
    "tool_kind: url|script|builtin": "validation.bad_tool_kind",
    "Nie znaleziono narzędzia.": "validation.tool_not_found",
    "pid required": "validation.pid_required",
    "Nieprawidłowe space_id.": "validation.bad_space_id",
    "Nieznany typ raportu.": "validation.bad_report_type",
    "Nieprawidłowe space_id.": "validation.bad_space_id",
    "name required": "validation.name_required",
    "label_required": "validation.label_required",
    "tenant_required": "validation.tenant_required",
    "bad_field": "validation.bad_field",
    "bad_type": "validation.bad_type",
    "empty_oids": "validation.empty_oids",
    "dest_required": "validation.dest_required",
    "source_required": "validation.source_required",
    "bad_package": "validation.bad_package",
    "bad_barcode": "validation.bad_barcode",
    "bad_kind": "validation.bad_kind",
    "bad_space": "validation.bad_space",
    "bad_state": "validation.bad_state",
    "view_only": "validation.view_only",
    "bad_multipart": "validation.bad_multipart",
    "file_required": "validation.file_required",
    "bad_filename": "validation.bad_filename",
    "too_large": "validation.too_large",
    "bad_path": "validation.bad_path",
    "not_ready": "validation.not_ready",
    "missing_file": "validation.missing_file",
    "empty": "validation.empty",
    "bad_agent": "validation.bad_agent",
    "bad_name": "validation.bad_name",
    "bad_kind": "validation.bad_kind",
    "bad_canonical": "validation.bad_canonical",
    "bad_approver": "validation.bad_approver",
    "bad_decision": "validation.bad_decision",
    "bad_user": "validation.bad_user",
    "bad_root": "validation.bad_root",
    "bad_body": "validation.bad_body",
    "bad_request": "validation.bad_request",
    "label_required": "validation.label_required",
    "tenant_required": "validation.tenant_required",
    "method": "validation.method_not_allowed",
    "forbidden": "validation.forbidden",
    "bad_ip": "validation.bad_ip",
    "bad_id": "validation.bad_id",
    "bad_form": "validation.bad_form",
    "bad_json": "validation.bad_json",
    "bad_user_id": "validation.bad_user_id",
    "bad_batch": "validation.bad_batch",
    "bad_canonical": "validation.bad_canonical",
    "bad_scope": "validation.bad_scope",
    "bad_description": "validation.bad_description",
    "would_lock_out": "validation.would_lock_out",
    "bad_email": "validation.bad_email",
    "bad_role": "validation.bad_role",
    "bad_name": "validation.bad_name",
    "bad_branch": "validation.bad_branch",
    "exists": "validation.exists",
    "self_change": "validation.self_change",
    "bad_account": "validation.bad_account",
    "bad_space": "validation.bad_space",
    "bad_type": "validation.bad_type",
    "bad_asset": "validation.bad_asset",
    "too_many": "validation.too_many",
    "self_relation": "validation.self_relation",
    "bad_license": "validation.bad_license",
    "bad_approver": "validation.bad_approver",
    "bad_decision": "validation.bad_decision",
    "bad_user": "validation.bad_user",
    "bad_root": "validation.bad_root",
    
    # More specific
    "Brak klucza podpisu komend.": "common.no_signer",
    "Brak zapisu.": "common.no_record",
    "Nieprawidłowy format JSON.": "common.invalid_json",
    "Błąd parsowania formularza: ": "common.form_parse_error",
    "Błąd odczytu pliku.": "common.file_read_error",
    "user_id musi być UUID.": "common.user_id_uuid",
    "Nieprawidłowy identyfikator agenta.": "common.bad_agent_id",
    "Brak hostów failed/expired w tym zadaniu (tylko deploy_msi).": "distribution.no_failed_hosts",
    "Podaj nazwę grupy.": "smart_groups.name_required",
    "Podaj kanoniczną tożsamość (DOMENA\\user).": "smart_groups.canonical_required",
}

# Process Go files
go_files = []
for root, dirs, files in os.walk('src/server/internal/api'):
    for f in files:
        if f.endswith('.go') and not f.endswith('_test.go'):
            go_files.append(os.path.join(root, f))

total_replacements = [0]  # Use list for mutable counter

for filepath in go_files:
    with open(filepath, 'r', encoding='utf-8') as f:
        content = f.read()
    
    original_content = content
    
    # Pattern: writeErr(w, status, "code", "Polish message")
    pattern = r'writeErr\(w,\s*(\d+),\s*"([^"]+)",\s*"([^"]+)"\)'
    
    def replace_writeErr(match):
        status = match.group(1)
        code = match.group(2)
        message = match.group(3)
        
        # Check if message is in our mapping
        if message in error_mapping:
            key = error_mapping[message]
            total_replacements[0] += 1
            return f's.writeErrI18n(w, r, {status}, "{code}", "{key}", nil)'
        # Check for partial matches
        for polish, key in error_mapping.items():
            if polish in message and len(polish) > 10:  # Only match substantial strings
                total_replacements[0] += 1
                return f's.writeErrI18n(w, r, {status}, "{code}", "{key}", nil)'
        
        # If no match, keep original
        return match.group(0)
    
    content = re.sub(pattern, replace_writeErr, content)
    
    # Also handle: writeErr(w, status, "code", "message with " + var + " concatenation")
    pattern2 = r'writeErr\(w,\s*(\d+),\s*"([^"]+)",\s*"([^"]+)"\s*\+\s*([^)]+)\)'
    def replace_writeErr2(match):
        status = match.group(1)
        code = match.group(2)
        message = match.group(3)
        rest = match.group(4)
        
        if message in error_mapping:
            key = error_mapping[message]
            total_replacements[0] += 1
            return f's.writeErrI18n(w, r, {status}, "{code}", "{key}", map[string]any{{"detail": {rest}}})'
        for polish, key in error_mapping.items():
            if polish in message and len(polish) > 10:
                total_replacements[0] += 1
                return f's.writeErrI18n(w, r, {status}, "{code}", "{key}", map[string]any{{"detail": {rest}}})'
        return match.group(0)
    
    content = re.sub(pattern2, replace_writeErr2, content)
    
    if content != original_content:
        with open(filepath, 'w', encoding='utf-8') as f:
            f.write(content)
        print(f"Updated: {filepath}")

print(f"Total replacements: {total_replacements[0]}")