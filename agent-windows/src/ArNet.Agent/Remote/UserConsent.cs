using System.Globalization;
using System.Runtime.InteropServices;
using System.Runtime.Versioning;

namespace ArNet.Agent.Remote;

/// <summary>
/// Remote access consent: message box in the interactive user session (WTSSendMessage).
/// </summary>
[SupportedOSPlatform("windows")]
internal static class UserConsent
{
    private const int MbYesNo = 0x00000004;
    private const int MbIconQuestion = 0x00000020;
    private const int MbTopmost = 0x00040000;
    private const int MbSetForeground = 0x00010000;
    private const int IdYes = 6;
    private const int TimeoutSec = 60;

    /// <summary>
    /// Ask the console / active session user to allow remote desktop. Returns false on timeout or No.
    /// When no interactive session exists, returns true (kiosk / no user to ask).
    /// </summary>
    public static bool RequestRemoteDesktop(string? operatorHint, ILogger? log, CultureInfo? culture = null)
    {
        if (!OperatingSystem.IsWindows()) return true;

        var sessionId = WTSGetActiveConsoleSessionId();
        if (sessionId == 0xFFFFFFFF)
        {
            log?.LogInformation(GetString("Consent_NoSession_Allow", culture));
            return true;
        }

        var title = GetString("Consent_RemoteDesktop_Title", culture);
        var who = string.IsNullOrWhiteSpace(operatorHint) ? GetString("Consent_Operator_Default", culture) : operatorHint.Trim();
        var message = string.Format(culture ?? CultureInfo.CurrentCulture,
            GetString("Consent_RemoteDesktop_Message", culture), who);

        var ok = WTSSendMessage(
            IntPtr.Zero,
            sessionId,
            title,
            title.Length,
            message,
            message.Length,
            MbYesNo | MbIconQuestion | MbTopmost | MbSetForeground,
            TimeoutSec,
            out var response,
            true);

        if (!ok)
        {
            var err = Marshal.GetLastWin32Error();
            log?.LogWarning(string.Format(culture ?? CultureInfo.CurrentCulture, GetString("Consent_WTSSendMessage_Failed", culture), err));
            // Fail closed when we intended to ask but could not show UI.
            return false;
        }

        var allowed = response == IdYes;
        log?.LogInformation("Remote consent: session={Sid} response={Resp} allowed={Ok}", sessionId, response, allowed);
        return allowed;
    }

    private static string GetString(string key, CultureInfo? culture)
    {
        return Resources.ResourceManager.GetString(key, culture) ?? key;
    }

    [DllImport("kernel32.dll")]
    private static extern uint WTSGetActiveConsoleSessionId();

    [DllImport("wtsapi32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern bool WTSSendMessage(
        IntPtr hServer,
        uint sessionId,
        string pTitle,
        int titleLength,
        string pMessage,
        int messageLength,
        int style,
        int timeout,
        out int pResponse,
        bool bWait);
}
