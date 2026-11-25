import Adw from 'gi://Adw?version=1';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Gtk from 'gi://Gtk?version=4.0';

import {
    APP_ID, REFRESH_SECONDS, formatCount, formatDuration, formatEstimate, readReport,
} from './extension/report.js';

const directory = Gio.File.new_for_uri(import.meta.url).get_parent();
const builtCollector = directory.resolve_relative_path('build/token-meter');
const collector = builtCollector.query_exists(null)
    ? builtCollector.get_path()
    : directory.get_child('token-meter').get_path();

const periods = ['today', 'week', 'all'];
const app = new Adw.Application({application_id: APP_ID});
let window = null;

app.connect('activate', () => {
    if (window) {
        window.present();
        return;
    }

    const dashboard = new Adw.ApplicationWindow({
        application: app,
        title: 'Token Meter',
        default_width: 680,
        default_height: 700,
    });
    window = dashboard;

    const toolbar = new Adw.ToolbarView();
    dashboard.set_content(toolbar);
    const header = new Adw.HeaderBar();
    toolbar.add_top_bar(header);
    const refresh = new Gtk.Button({
        icon_name: 'view-refresh-symbolic',
        tooltip_text: 'Refresh usage',
    });
    header.pack_end(refresh);

    const scroller = new Gtk.ScrolledWindow({hscrollbar_policy: Gtk.PolicyType.NEVER});
    toolbar.set_content(scroller);
    const clamp = new Adw.Clamp({maximum_size: 640, tightening_threshold: 470});
    scroller.set_child(clamp);
    const content = new Gtk.Box({
        orientation: Gtk.Orientation.VERTICAL,
        spacing: 24,
        margin_top: 24,
        margin_bottom: 24,
        margin_start: 24,
        margin_end: 24,
    });
    clamp.set_child(content);

    const heading = new Gtk.Box({spacing: 12});
    const title = new Gtk.Label({
        label: 'Codex usage',
        xalign: 0,
        hexpand: true,
        css_classes: ['title-1'],
    });
    heading.append(title);
    const range = Gtk.DropDown.new_from_strings(['Today', 'Last 7 days', 'All time']);
    range.set_valign(Gtk.Align.CENTER);
    heading.append(range);
    content.append(heading);

    const overview = new Adw.PreferencesGroup();
    content.append(overview);
    const metrics = [];
    for (const [label, format, subtitle] of [
        ['Total tokens', usage => formatCount(usage.total_tokens)],
        ['Active work time', usage => formatDuration(usage.work_seconds), 'Completed and interrupted Codex turns'],
        ['Input tokens', usage => formatCount(usage.input_tokens)],
        ['Cached input tokens', usage => formatCount(usage.cached_input_tokens)],
        ['Cache-write tokens', usage => formatCount(usage.cache_write_input_tokens)],
        ['Output tokens', usage => formatCount(usage.output_tokens)],
        ['Estimated API cost', formatEstimate],
    ]) {
        const row = new Adw.ActionRow({title: label});
        if (subtitle)
            row.set_subtitle(subtitle);
        const value = new Gtk.Label({label: '—', css_classes: ['numeric']});
        row.add_suffix(value);
        overview.add(row);
        metrics.push({value, format});
    }

    const models = new Adw.PreferencesGroup({title: 'By model'});
    content.append(models);
    const modelRows = [];
    const status = new Gtk.Label({xalign: 0, wrap: true, css_classes: ['dim-label']});
    content.append(status);

    const cancellable = new Gio.Cancellable();
    let report = null;
    let failure = null;
    let busy = false;
    function render() {
        for (const row of modelRows)
            models.remove(row);
        modelRows.length = 0;

        if (!report) {
            models.set_visible(false);
            status.set_label(failure ?? 'Reading local Codex sessions…');
            return;
        }

        const usage = report[periods[range.get_selected()]];
        for (const {value, format} of metrics)
            value.set_label(format(usage));
        for (const model of usage.models) {
            const row = new Adw.ActionRow();
            row.set_use_markup(false);
            row.set_title(model.model);
            row.set_subtitle(formatCount(model.total_tokens) + ' tokens');
            row.add_suffix(new Gtk.Label({label: formatEstimate(model)}));
            models.add(row);
            modelRows.push(row);
        }
        models.set_visible(modelRows.length > 0);

        const messages = ['Standard OpenAI API estimate from local Codex logs.'];
        if (usage.unpriced_tokens > 0)
            messages.push(formatCount(usage.unpriced_tokens) + ' tokens have no price estimate.');
        if (report.rollout_files === 0)
            messages.push('No Codex session logs found.');
        else if (usage.total_tokens === 0)
            messages.push('No token usage recorded in this period.');
        if (report.skipped_records > 0)
            messages.push(formatCount(report.skipped_records) + ' unreadable log records skipped.');
        if (failure)
            messages.push(failure);
        status.set_label(messages.join(' '));
    }

    async function load() {
        if (busy)
            return;
        busy = true;
        refresh.set_sensitive(false);
        try {
            report = await readReport(collector, cancellable);
            failure = null;
        } catch (error) {
            failure = 'Refresh failed: ' + error.message;
        } finally {
            busy = false;
            if (!cancellable.is_cancelled()) {
                refresh.set_sensitive(true);
                render();
            }
        }
    }

    range.connect('notify::selected', render);
    refresh.connect('clicked', load);
    const timer = GLib.timeout_add_seconds(GLib.PRIORITY_DEFAULT, REFRESH_SECONDS, () => {
        void load();
        return GLib.SOURCE_CONTINUE;
    });
    dashboard.connect('close-request', () => {
        GLib.Source.remove(timer);
        cancellable.cancel();
        window = null;
        return false;
    });

    render();
    dashboard.present();
    void load();
});

app.run(ARGV);
