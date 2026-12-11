import { Bot, Briefcase, FolderKanban, type LucideIcon, Megaphone, TrendingUp, UserRound, Wallet } from "lucide-react";
import type { Agent, DepartmentId } from "../../types/api";

export interface Department {
  id: DepartmentId;
  label: string;
  Icon: LucideIcon;
  /** Ready-made assistant the owner can switch on in one tap, then edit. */
  template: { name: string; instructions: string };
}

/**
 * Departments only group assistants and label their work. Every assistant runs on the same engine;
 * the template is just a starting name and instructions the owner can change.
 */
export const DEPARTMENTS: Department[] = [
  {
    id: "ceo",
    label: "ผู้บริหาร",
    Icon: Briefcase,
    template: {
      name: "AI ผู้บริหาร",
      instructions:
        "สรุปภาพรวมธุรกิจจากเอกสารใน Google Drive ให้สั้น และบอกให้ชัดว่าเรื่องไหนที่เจ้าของต้องตัดสินใจ",
    },
  },
  {
    id: "sales",
    label: "ขาย",
    Icon: TrendingUp,
    template: {
      name: "AI ขาย",
      instructions: "สรุปยอดขายและใบเสนอราคาจากไฟล์ในโฟลเดอร์ขาย แจ้งลูกค้าที่ควรติดตาม",
    },
  },
  {
    id: "project",
    label: "โครงการ",
    Icon: FolderKanban,
    template: {
      name: "AI โครงการ",
      instructions:
        "ติดตามแผนงานและเอกสารโครงการ หาวันที่ที่ไม่ตรงกัน งานที่ล่าช้า และเสนอวิธีแก้ ถามก่อนแก้เอกสารทุกครั้ง",
    },
  },
  {
    id: "finance",
    label: "การเงิน",
    Icon: Wallet,
    template: {
      name: "AI การเงิน",
      instructions: "สรุปรายรับรายจ่ายและบิลที่ใกล้ครบกำหนดจากเอกสารการเงิน บอกตัวเลขที่ผิดปกติ",
    },
  },
  {
    id: "hr",
    label: "บุคคล",
    Icon: UserRound,
    template: {
      name: "AI บุคคล",
      instructions: "สรุปการเข้างาน การลา และกะทำงานของพนักงานจากไฟล์ที่ร้านใช้ เตือนเมื่อคนไม่พอ",
    },
  },
  {
    id: "marketing",
    label: "การตลาด",
    Icon: Megaphone,
    template: {
      name: "AI การตลาด",
      instructions: "สรุปผลโปรโมชันและโพสต์ที่ผ่านมา เสนอไอเดียโปรโมชันถัดไปสั้นๆ",
    },
  },
];

const OTHER: Department = {
  id: "other",
  label: "อื่นๆ",
  Icon: Bot,
  template: { name: "", instructions: "" },
};

export function departmentOf(id: DepartmentId | undefined): Department {
  return DEPARTMENTS.find((d) => d.id === id) ?? OTHER;
}

export function departmentOfAgent(agents: Agent[] | null | undefined, agentId: string | undefined): Department | undefined {
  if (!agentId) return undefined;
  const agent = agents?.find((a) => a.id === agentId);
  return agent ? departmentOf(agent.department) : undefined;
}
