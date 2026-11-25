import Gio from 'gi://Gio';
import GLib from 'gi://GLib';

export const APP_ID = 'io.github.efesener_cs.TokenMeter';
export const REFRESH_SECONDS = 60;

const counts = new Intl.NumberFormat();
const compactCounts = new Intl.NumberFormat(undefined, {
    notation: 'compact',
    maximumFractionDigits: 1,
});
const dollars = new Intl.NumberFormat(undefined, {
    style: 'currency',
    currency: 'USD',
});

export function formatCount(value, compact = false) {
    return (compact ? compactCounts : counts).format(value);
}

export function formatDuration(seconds) {
    if (seconds === undefined)
        return '—';
    if (seconds < 60)
        return counts.format(seconds) + 's';

    const hours = Math.floor(seconds / 3600);
    const minutes = Math.floor(seconds / 60) % 60;
    return hours > 0
        ? counts.format(hours) + 'h ' + counts.format(minutes) + 'm'
        : counts.format(minutes) + 'm';
}

export function formatEstimate(usage) {
    if (usage.total_tokens > 0 && usage.total_tokens === usage.unpriced_tokens)
        return 'Unavailable';

    const amount = usage.estimated_usd > 0 && usage.estimated_usd < 0.01
        ? '< ' + dollars.format(0.01)
        : '≈ ' + dollars.format(usage.estimated_usd);
    return usage.unpriced_tokens > 0 ? amount + ' (partial)' : amount;
}

export function installedCollector() {
    return GLib.build_filenamev([GLib.get_user_data_dir(), 'token-meter', 'token-meter']);
}

export function readReport(executable, cancellable) {
    return new Promise((resolve, reject) => {
        const process = Gio.Subprocess.new(
            [executable],
            Gio.SubprocessFlags.STDOUT_PIPE | Gio.SubprocessFlags.STDERR_PIPE,
        );
        process.communicate_utf8_async(null, cancellable, (source, result) => {
            try {
                const [, stdout, stderr] = source.communicate_utf8_finish(result);
                if (!source.get_successful())
                    throw new Error(stderr.trim() || 'The usage collector exited unexpectedly.');
                resolve(JSON.parse(stdout));
            } catch (error) {
                if (cancellable.is_cancelled())
                    process.force_exit();
                reject(error);
            }
        });
    });
}
