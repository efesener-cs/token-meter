import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GioUnix from 'gi://GioUnix';
import GLib from 'gi://GLib';
import St from 'gi://St';

import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';

import {
    APP_ID, REFRESH_SECONDS, formatCount, formatDuration, formatEstimate, installedCollector, readReport,
} from './report.js';

export default class TokenMeterExtension extends Extension {
    enable() {
        this._cancellable = new Gio.Cancellable();
        this._loading = false;

        this._button = new PanelMenu.Button(0.5, 'Codex usage');
        this._label = new St.Label({text: 'Codex …', y_align: Clutter.ActorAlign.CENTER});
        this._button.add_child(this._label);

        this._today = this._addSummary('Reading local Codex sessions…');
        this._week = this._addSummary('');
        this._all = this._addSummary('');
        this._details = this._addSummary('');
        for (const item of [this._week, this._all, this._details])
            item.actor.hide();

        this._button.menu.addMenuItem(new PopupMenu.PopupSeparatorMenuItem());
        this._button.menu.addAction('Refresh usage', () => void this._refresh());
        const desktop = GioUnix.DesktopAppInfo.new(APP_ID + '.desktop');
        if (desktop) {
            this._button.menu.addAction('Open Token Meter', () => {
                try {
                    desktop.launch([], global.create_app_launch_context(0, -1));
                } catch (error) {
                    Main.notifyError('Could not open Token Meter', error.message);
                }
            });
        }

        Main.panel.addToStatusArea(this.uuid, this._button);
        this._timer = GLib.timeout_add_seconds(GLib.PRIORITY_DEFAULT, REFRESH_SECONDS, () => {
            void this._refresh();
            return GLib.SOURCE_CONTINUE;
        });
        void this._refresh();
    }

    _addSummary(text) {
        const item = new PopupMenu.PopupMenuItem(text, {reactive: false, can_focus: false});
        this._button.menu.addMenuItem(item);
        return item;
    }

    async _refresh() {
        if (this._loading)
            return;
        this._loading = true;
        const cancellable = this._cancellable;
        try {
            const {today, week, all, rollout_files: files} = await readReport(installedCollector(), cancellable);
            if (cancellable.is_cancelled())
                return;

            const cost = formatEstimate(today);
            const summary = [
                formatCount(today.total_tokens, true) + ' tok',
                formatDuration(today.work_seconds),
            ];
            if (cost !== 'Unavailable')
                summary.push(cost);
            this._label.set_text(files === 0 ? 'Codex —' : summary.join(' · '));
            for (const [item, name, usage] of [
                [this._today, 'Today', today],
                [this._week, 'Last 7 days', week],
                [this._all, 'All time', all],
            ]) {
                item.label.set_text([
                    name,
                    formatCount(usage.total_tokens) + ' tokens',
                    formatDuration(usage.work_seconds),
                    formatEstimate(usage),
                ].join('   '));
                item.actor.show();
            }

            this._details.actor.visible = files === 0 || today.unpriced_tokens > 0;
            this._details.label.set_text(files === 0 ? 'No Codex session logs found.'
                : formatCount(today.unpriced_tokens) + ' tokens without a price today');
        } catch (error) {
            if (!cancellable.is_cancelled()) {
                this._label.set_text('Codex —');
                this._today.label.set_text('Could not read Codex usage');
                this._week.actor.hide();
                this._all.actor.hide();
                this._details.actor.hide();
                console.warn('Token Meter: ' + error.message);
            }
        } finally {
            if (!cancellable.is_cancelled())
                this._loading = false;
        }
    }

    disable() {
        this._cancellable.cancel();
        this._cancellable = null;
        GLib.Source.remove(this._timer);
        this._timer = null;
        this._button.destroy();
        this._button = null;
        this._label = null;
        this._today = null;
        this._week = null;
        this._all = null;
        this._details = null;
    }
}
