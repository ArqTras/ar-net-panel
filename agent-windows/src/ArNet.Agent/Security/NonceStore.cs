using System.Collections.Concurrent;
using System.Text.Json;
using ArNet.Agent.Configuration;

namespace ArNet.Agent.Security;

/// <summary>
/// Persistent nonce store for command signing replay protection.
/// Stores nonces in a JSON file in the agent's data directory.
/// Uses sliding window eviction with 24-hour TTL.
/// </summary>
internal static class NonceStore
{
    private const string FileName = "command_nonces.json";
    private const int MaxNoncesPerAgent = 4096;
    private static readonly TimeSpan NonceTTL = TimeSpan.FromHours(24);
    private static readonly TimeSpan CleanupInterval = TimeSpan.FromHours(1);

    private static readonly ConcurrentDictionary<string, ConcurrentDictionary<string, DateTime>> Store = new();
    private static readonly object FileLock = new();
    private static string? _dataDir;
    private static Timer? _cleanupTimer;
    private static bool _initialized;

    /// <summary>
    /// Initializes the nonce store with the agent's data directory.
    /// Loads existing nonces from disk and starts the background cleanup timer.
    /// </summary>
    public static void Initialize(AgentOptions options)
    {
        if (_initialized) return;
        _dataDir = options.DataDir;
        LoadFromDisk();
        StartCleanupTimer();
        _initialized = true;
    }

    /// <summary>
    /// Attempts to use a nonce for the given agent.
    /// Returns true if the nonce was not previously used (and stores it).
    /// Returns false if the nonce was already used (replay attack).
    /// </summary>
    public static bool TryUseNonce(string agentId, string nonce)
    {
        if (string.IsNullOrWhiteSpace(agentId) || string.IsNullOrWhiteSpace(nonce))
            return false;

        var agentStore = Store.GetOrAdd(agentId, _ => new ConcurrentDictionary<string, DateTime>());

        // Check if nonce already exists (replay)
        if (agentStore.ContainsKey(nonce))
            return false;

        // Evict old entries if cache is too large
        if (agentStore.Count >= MaxNoncesPerAgent)
        {
            EvictOldEntries(agentStore);
        }

        // Add the nonce
        agentStore.TryAdd(nonce, DateTime.UtcNow);

        // Persist to disk (async, best effort)
        _ = Task.Run(() => SaveToDisk());

        return true;
    }

    /// <summary>
    /// Checks if a nonce is valid (not used) without storing it.
    /// </summary>
    public static bool VerifyNonce(string agentId, string nonce)
    {
        if (string.IsNullOrWhiteSpace(agentId) || string.IsNullOrWhiteSpace(nonce))
            return true; // Not found = not used

        if (Store.TryGetValue(agentId, out var agentStore))
        {
            return !agentStore.ContainsKey(nonce);
        }
        return true;
    }

    /// <summary>
    /// Loads nonces from the JSON file on disk.
    /// </summary>
    private static void LoadFromDisk()
    {
        if (string.IsNullOrEmpty(_dataDir))
            return;

        var path = Path.Combine(_dataDir, FileName);
        try
        {
            if (!File.Exists(path))
                return;

            var json = File.ReadAllText(path);
            var data = JsonSerializer.Deserialize<Dictionary<string, Dictionary<string, DateTime>>>(json);
            if (data == null)
                return;

            var cutoff = DateTime.UtcNow - NonceTTL;
            foreach (var (agentId, nonces) in data)
            {
                var agentStore = new ConcurrentDictionary<string, DateTime>();
                foreach (var (nonce, usedAt) in nonces)
                {
                    // Only load nonces that haven't expired
                    if (usedAt > cutoff)
                    {
                        agentStore.TryAdd(nonce, usedAt);
                    }
                }
                if (agentStore.Count > 0)
                {
                    Store.TryAdd(agentId, agentStore);
                }
            }
        }
        catch (Exception)
        {
            // Ignore errors - start fresh
            Store.Clear();
        }
    }

    /// <summary>
    /// Saves nonces to the JSON file on disk.
    /// </summary>
    private static void SaveToDisk()
    {
        if (string.IsNullOrEmpty(_dataDir))
            return;

        var path = Path.Combine(_dataDir, FileName);
        var tmpPath = path + ".tmp";

        try
        {
            lock (FileLock)
            {
                var data = new Dictionary<string, Dictionary<string, DateTime>>();
                foreach (var (agentId, nonces) in Store)
                {
                    var agentNonces = new Dictionary<string, DateTime>();
                    foreach (var (nonce, usedAt) in nonces)
                    {
                        agentNonces[nonce] = usedAt;
                    }
                    if (agentNonces.Count > 0)
                    {
                        data[agentId] = agentNonces;
                    }
                }

                var json = JsonSerializer.Serialize(data, new JsonSerializerOptions { WriteIndented = true });
                File.WriteAllText(tmpPath, json);
                File.Move(tmpPath, path, overwrite: true);
            }
        }
        catch (Exception)
        {
            // Best effort - ignore errors
            try { File.Delete(tmpPath); } catch { }
        }
    }

    /// <summary>
    /// Starts the background cleanup timer.
    /// </summary>
    private static void StartCleanupTimer()
    {
        _cleanupTimer = new Timer(_ => CleanupExpired(), null, CleanupInterval, CleanupInterval);
    }

    /// <summary>
    /// Stops the background cleanup timer.
    /// </summary>
    public static void Stop()
    {
        _cleanupTimer?.Dispose();
        _cleanupTimer = null;
    }

    /// <summary>
    /// Removes expired nonces from memory and persists the cleaned store to disk.
    /// </summary>
    private static void CleanupExpired()
    {
        var cutoff = DateTime.UtcNow - NonceTTL;
        bool modified = false;

        foreach (var (agentId, agentStore) in Store)
        {
            var toRemove = new List<string>();
            foreach (var (nonce, usedAt) in agentStore)
            {
                if (usedAt < cutoff)
                {
                    toRemove.Add(nonce);
                }
            }
            foreach (var nonce in toRemove)
            {
                if (agentStore.TryRemove(nonce, out _))
                {
                    modified = true;
                }
            }
            // Remove empty agent stores
            if (agentStore.IsEmpty)
            {
                Store.TryRemove(agentId, out _);
                modified = true;
            }
        }

        if (modified)
        {
            SaveToDisk();
        }
    }

    /// <summary>
    /// Evicts old entries when the store reaches its capacity limit.
    /// Removes approximately half the entries (oldest first).
    /// </summary>
    private static void EvictOldEntries(ConcurrentDictionary<string, DateTime> agentStore)
    {
        var entries = agentStore.OrderBy(kvp => kvp.Value).Take(MaxNoncesPerAgent / 2).ToList();
        foreach (var (nonce, _) in entries)
        {
            agentStore.TryRemove(nonce, out _);
        }
    }
}