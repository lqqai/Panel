import WidgetKit
import SwiftUI

struct PanelSummary: Decodable {
    let nodes_total: Int
    let nodes_online: Int
    let local_cpu_pct: Double
    let local_mem_pct: Double
    let local_disk_pct: Double
    let alerts_24h: Int
    let expiring_certs: Int
    let version: String
}

struct PanelEntry: TimelineEntry {
    let date: Date
    let summary: PanelSummary
}

struct PanelProvider: TimelineProvider {
    func placeholder(in context: Context) -> PanelEntry {
        PanelEntry(date: .now, summary: PanelSummary(nodes_total: 4, nodes_online: 4, local_cpu_pct: 12.3, local_mem_pct: 41.2, local_disk_pct: 28.0, alerts_24h: 0, expiring_certs: 0, version: "v1.1.0"))
    }

    func getSnapshot(in context: Context, completion: @escaping (PanelEntry) -> Void) {
        completion(placeholder(in: context))
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<PanelEntry>) -> Void) {
        let defaults = UserDefaults(suiteName: "group.ai.lqq.panel")
        guard let baseURL = defaults?.string(forKey: "panel_url"),
              let token = defaults?.string(forKey: "panel_token"),
              let url = URL(string: baseURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + "/api/v1/mobile/widget-summary") else {
            let entry = placeholder(in: context)
            completion(Timeline(entries: [entry], policy: .after(.now.addingTimeInterval(900))))
            return
        }
        var req = URLRequest(url: url)
        req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        URLSession.shared.dataTask(with: req) { data, _, _ in
            struct Envelope: Decodable { let data: PanelSummary }
            let summary = data.flatMap { try? JSONDecoder().decode(Envelope.self, from: $0).data } ?? placeholder(in: context).summary
            completion(Timeline(entries: [PanelEntry(date: .now, summary: summary)], policy: .after(.now.addingTimeInterval(900))))
        }.resume()
    }
}

struct PanelWidgetView: View {
    var entry: PanelEntry
    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text("Panel")
                    .font(.headline)
                Spacer()
                Text("\(entry.summary.nodes_online)/\(entry.summary.nodes_total)")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(entry.summary.nodes_online == entry.summary.nodes_total ? .green : .orange)
            }
            HStack {
                VStack(alignment: .leading) {
                    Text("CPU").font(.caption2).foregroundStyle(.secondary)
                    Text(String(format: "%.0f%%", entry.summary.local_cpu_pct)).font(.subheadline.monospacedDigit())
                }
                Spacer()
                VStack(alignment: .leading) {
                    Text("MEM").font(.caption2).foregroundStyle(.secondary)
                    Text(String(format: "%.0f%%", entry.summary.local_mem_pct)).font(.subheadline.monospacedDigit())
                }
                Spacer()
                VStack(alignment: .leading) {
                    Text("DISK").font(.caption2).foregroundStyle(.secondary)
                    Text(String(format: "%.0f%%", entry.summary.local_disk_pct)).font(.subheadline.monospacedDigit())
                }
            }
            Text("Alerts 24h: \(entry.summary.alerts_24h) · Certs: \(entry.summary.expiring_certs)")
                .font(.caption2)
                .foregroundStyle(.secondary)
        }
        .padding(12)
    }
}

@main
struct PanelWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "PanelWidget", provider: PanelProvider()) { entry in
            PanelWidgetView(entry: entry)
        }
        .configurationDisplayName("Panel 集群状态")
        .description("实时查看在线节点数、CPU/内存/磁盘与告警。")
        .supportedFamilies([.systemSmall, .systemMedium])
    }
}
