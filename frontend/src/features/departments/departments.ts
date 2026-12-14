import { Bot, Briefcase, FolderKanban, type LucideIcon, Megaphone, TrendingUp, UserRound, Wallet } from "lucide-react";
import type { Agent, DepartmentId } from "../../types/api";

export interface Department {
  id: DepartmentId;
  label: string;
  Icon: LucideIcon;
  /** Ready-made assistant the owner can switch on in one tap, then edit. */
  template: { name: string; instructions: string };
  /** One line for the department list. */
  summary: string;
  /** A sample LINE exchange shown beside the department. Demo copy only. */
  example: { ask: string; reply: string };
}

/**
 * Departments only group assistants and label their work. Every assistant runs on the same engine;
 * the template is just a starting name and instructions the owner can change.
 */
export const DEPARTMENTS: Department[] = [
  {
    id: "ceo",
    summary: "ภาพรวมธุรกิจและเรื่องที่ต้องตัดสินใจ",
    example: {
      ask: "สัปดาห์นี้มีเรื่องอะไรที่ผมต้องตัดสินใจบ้าง",
      reply: "มี 3 เรื่องครับ: ราคาวัตถุดิบขึ้น 8%, ต่อสัญญาเช่าสาขา 2 และโปรโมชันเดือนหน้า สรุปไว้ใน Google Docs แล้วครับ",
    },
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
    summary: "ยอดขาย ใบเสนอราคา และลูกค้าที่ควรตาม",
    example: {
      ask: "เมื่อวานขายได้เท่าไหร่",
      reply: "เมื่อวานขายได้ 18,450 บาท สูงกว่าวันก่อน 12% เมนูขายดีคือชานมไข่มุกบราวน์ชูการ์ครับ",
    },
    label: "ขาย",
    Icon: TrendingUp,
    template: {
      name: "AI ขาย",
      instructions: "สรุปยอดขายและใบเสนอราคาจากไฟล์ในโฟลเดอร์ขาย แจ้งลูกค้าที่ควรติดตาม",
    },
  },
  {
    id: "project",
    summary: "แผนงาน เอกสาร และงานที่ล่าช้า",
    example: {
      ask: "แผนเปิดสาขา 2 มีอะไรต้องแก้ไหม",
      reply: "เจอวันที่ไม่ตรงกัน 2 จุดครับ ผมเสนอวิธีแก้ไว้แล้ว กดอนุมัติก่อน ผมถึงจะแก้เอกสารให้",
    },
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
    summary: "รายรับรายจ่ายและบิลที่ใกล้ครบกำหนด",
    example: {
      ask: "มีบิลอะไรต้องจ่ายสัปดาห์นี้",
      reply: "มี 2 บิลครับ: ค่าเช่า 25,000 บาท (ศุกร์นี้) และค่านมสด 6,200 บาท (พรุ่งนี้)",
    },
    label: "การเงิน",
    Icon: Wallet,
    template: {
      name: "AI การเงิน",
      instructions: "สรุปรายรับรายจ่ายและบิลที่ใกล้ครบกำหนดจากเอกสารการเงิน บอกตัวเลขที่ผิดปกติ",
    },
  },
  {
    id: "hr",
    summary: "การเข้างาน การลา และกะทำงาน",
    example: {
      ask: "พรุ่งนี้คนพอไหม",
      reply: "กะเช้าขาด 1 คนครับ น้องฝ้ายลาป่วย แนะนำให้เรียกน้องบีมเข้าแทน",
    },
    label: "บุคคล",
    Icon: UserRound,
    template: {
      name: "AI บุคคล",
      instructions: "สรุปการเข้างาน การลา และกะทำงานของพนักงานจากไฟล์ที่ร้านใช้ เตือนเมื่อคนไม่พอ",
    },
  },
  {
    id: "marketing",
    summary: "โปรโมชันและไอเดียโพสต์",
    example: {
      ask: "เดือนหน้าทำโปรอะไรดี",
      reply: "ลองโปร “ซื้อ 2 แก้ว ลด 15 บาท” ช่วงบ่ายครับ ช่วงนั้นยอดตกที่สุดในสัปดาห์",
    },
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
  summary: "ผู้ช่วยที่ยังไม่ได้จัดแผนก",
  example: { ask: "", reply: "" },
};

export function departmentOf(id: DepartmentId | undefined): Department {
  return DEPARTMENTS.find((d) => d.id === id) ?? OTHER;
}

export function departmentOfAgent(agents: Agent[] | null | undefined, agentId: string | undefined): Department | undefined {
  if (!agentId) return undefined;
  const agent = agents?.find((a) => a.id === agentId);
  return agent ? departmentOf(agent.department) : undefined;
}
