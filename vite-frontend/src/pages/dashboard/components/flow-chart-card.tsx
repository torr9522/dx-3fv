import {
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";

import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import { PageEmptyState } from "@/components/page-state";
import {
  computeFlowYAxisScale,
  formatFlowAxisTick,
  type FlowChartPoint,
} from "./flow-chart-scale";

interface FlowChartCardProps {
  statisticsFlowsCount: number;
  chartData: FlowChartPoint[];
  formatFlow: (value: number, unit?: string) => string;
}

export const FlowChartCard = ({
  statisticsFlowsCount,
  chartData,
  formatFlow,
}: FlowChartCardProps) => {
  const { domain, ticks } = computeFlowYAxisScale(chartData);

  return (
    <Card className="mb-6 lg:mb-8">
      <CardHeader className="pb-3">
        <div className="flex items-center gap-2">
          <svg
            aria-hidden="true"
            className="w-5 h-5 text-primary"
            fill="currentColor"
            viewBox="0 0 20 20"
          >
            <path d="M2 10a8 8 0 018-8v8h8a8 8 0 11-16 0z" />
            <path d="M12 2.252A8.014 8.014 0 0117.748 8H12V2.252z" />
          </svg>
          <h2 className="text-lg lg:text-xl font-semibold text-foreground">
            24小时流量统计
          </h2>
        </div>
      </CardHeader>
      <CardBody className="pt-0">
        {statisticsFlowsCount === 0 ? (
          <PageEmptyState className="h-48" message="暂无流量统计数据" />
        ) : (
          <div className="h-64 lg:h-80 w-full">
            <ResponsiveContainer height="100%" width="100%">
              <LineChart
                data={chartData}
                margin={{ top: 16, right: 12, left: 4, bottom: 0 }}
              >
                <XAxis
                  axisLine={false}
                  dataKey="time"
                  tick={{ fill: "currentColor", opacity: 0.5, fontSize: 12 }}
                  tickLine={false}
                />
                <YAxis
                  axisLine={false}
                  domain={domain}
                  tick={{ fill: "currentColor", opacity: 0.5, fontSize: 12 }}
                  tickFormatter={formatFlowAxisTick}
                  tickLine={false}
                  ticks={ticks}
                  type="number"
                  width={56}
                />
                <Tooltip
                  content={({
                    active,
                    payload,
                    label,
                  }: {
                    active?: boolean;
                    payload?: Array<{ value?: number | string }>;
                    label?: string | number;
                  }) => {
                    if (active && payload && payload.length) {
                      const firstValue = payload[0]?.value;
                      const numericValue =
                        typeof firstValue === "number"
                          ? firstValue
                          : Number(firstValue);
                      const flowValue = Number.isFinite(numericValue)
                        ? numericValue
                        : 0;

                      return (
                        <div className="bg-white/20 dark:bg-black/20 backdrop-blur-3xl border border-white/50 rounded-2xl p-3 shadow-lg">
                          <p className="font-medium text-foreground">{`时间: ${label}`}</p>
                          <p className="text-primary font-semibold">
                            {`流量: ${formatFlow(flowValue)}`}
                          </p>
                        </div>
                      );
                    }

                    return null;
                  }}
                />
                <Line
                  activeDot={{
                    r: 4,
                    stroke: "#007AFF",
                    strokeWidth: 2,
                    fill: "#ffffff",
                  }}
                  dataKey="flow"
                  dot={{ fill: "#ffffff", stroke: "#007AFF", strokeWidth: 2, r: 3 }}
                  stroke="#007AFF"
                  strokeWidth={2}
                  type="monotone"
                />
              </LineChart>
            </ResponsiveContainer>
          </div>
        )}
      </CardBody>
    </Card>
  );
};
