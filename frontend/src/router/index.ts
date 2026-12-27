import { ref } from "vue";
import type { Page } from "../types/navigation";
import {
  House,
  UsersRound,
  FileText,
  Wallet,
  Wrench,
  ChartColumn,
  Settings2,
} from "lucide-vue-next";
export const nav = [
  ["房源", House],
  ["租客", UsersRound],
  ["合同", FileText],
  ["账单", Wallet],
  ["维修", Wrench],
  ["统计", ChartColumn],
  ["设置", Settings2],
] as const;
export const page = ref<Page>("房源");
