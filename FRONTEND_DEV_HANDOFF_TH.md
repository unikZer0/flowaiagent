# Frontend → Dev handoff (ภาษาไทย)

เอกสารนี้สรุปสถานะหน้าเว็บบน branch `frontend-dev` และรายการที่ Backend/API ต้องทำต่อ เพื่อให้ Demo 3 เรื่องทำงานจริงตาม `Flow_AI_Workforce_Prototype_7Day.md` โดยไม่แสดงข้อมูลจำลองเป็นผลลัพธ์จริง

## สถานะ Frontend ตอนนี้

- มีหน้าเข้าสู่ระบบ, หน้าหลัก/ความคืบหน้างาน, ผู้ช่วย AI, การเชื่อมต่อ, งานประจำ และการอนุมัติ
- คำสั่งเชื่อมบริการและการอ่าน/ตัดสินใจต่าง ๆ แยกไว้ใน `frontend/src/services/api/flowApi.ts` และพิมพ์ชนิดข้อมูลใน `frontend/src/types/api.ts`
- ค่าเริ่มต้นของ frontend เปลี่ยนเป็นเรียก Backend; เปิด mock ได้เฉพาะเมื่อตั้ง `VITE_USE_MOCKS=true`
- แถบ Demo ระบุแล้วว่าเป็นตัวอย่างบนเว็บ ไม่ได้ส่ง LINE จริง
- `npm run build` ผ่านหลังเปลี่ยนข้อความเป็นภาษาไทย

## งาน Dev ที่ต้องทำต่อ

### P0 — กำหนดผู้ช่วยที่รับข้อความจาก LINE

Prototype ระบุว่าลูกค้าต้องเลือก default agent เอง แต่ API contract ปัจจุบันไม่มี field หรือ operation สำหรับบันทึกการเลือกนี้ และหน้าเว็บจึงยังไม่มีทางเลือกที่บันทึกกับ Backend ได้

ข้อเสนอสำหรับ prototype ที่รองรับ LINE OA เดียวต่อบริษัท:

- เพิ่ม `PUT /api/v1/line/default-agent` (`operationId: setDefaultLineAgent`)
- Request: `{ "agent_id": "<uuid>" }`
- Response: object แสดง `connection_id` และ `agent_id` ที่ตั้งเป็นค่าเริ่มต้น
- Backend ต้องยืนยัน tenant จาก session, LINE connection เป็นของบริษัทนั้นและยังเชื่อมอยู่, Agent เป็นของบริษัทเดียวกัน/เปิดใช้งาน/มี LINE connection และมีสิทธิ์เรียกใช้
- การยกเลิกหรือปิด Agent/LINE connection ต้องทำให้ routing ไม่ส่งงานไปยัง Agent ที่ใช้ไม่ได้ และตอบข้อผิดพลาดแบบชัดเจน
- เพิ่ม `GET` ที่อ่านค่านี้ (หรือ field ใน response ของ `GET /connections`) เพื่อให้หน้าเว็บแสดงค่าหลัง refresh ได้

นี่เป็น **ข้อเสนอ** เท่านั้น ยังไม่ได้แก้ canonical `Flow_AI_Workforce_API.yml` เพราะต้องยืนยัน contract กับทีมก่อน

### P0 — ต่อ API จริงและยืนยันเส้นทางครบ

ตรวจ API ที่ frontend ใช้อยู่กับ route จริงใน Backend: login/company, connections และ test, LINE binding code, Google OAuth, agents/activation, executions, tasks/transitions/test run, approvals/decision

- อย่าให้ production fallback ไป mock เมื่อ API ล้มเหลว
- สถานะ execution ต้องมาจาก Backend polling/response จริง ไม่สร้าง completed state จาก client
- Google OAuth callback ต้องกลับหน้าเว็บและ refresh connection state ได้
- ถ้า server ยังไม่รองรับ operation ใด ให้ปิด action นั้นหรือแสดงสถานะ “ยังไม่พร้อม” แทนการทำสำเร็จปลอม

### P0 — ทดสอบ Demo 01 และการเชื่อมต่อ

- เข้าระบบด้วย demo identity ที่อนุญาต
- ต่อ Google Drive ผ่าน OAuth และยืนยันว่า scope/ไฟล์เป็นของบัญชีทดสอบ
- ต่อ LINE OA ด้วย credentials ที่เข้ารหัสฝั่ง Backend, ตั้ง webhook URL/HTTPS, ตรวจ signature และผูก LINE user ด้วย binding code
- ส่งข้อความใหม่ผ่าน LINE แล้วเห็น execution เปลี่ยนสถานะจริงและลิงก์ Google Docs ที่ตรวจสอบได้
- ลอง duplicate event, invalid signature, provider error และสิทธิ์ข้าม tenant แล้วต้องไม่เกิดงานซ้ำ/ไม่เปิดข้อมูล

### P1 — ทดสอบ Demo 02 และ 03

- งานประจำต้องยังไม่ทำงานก่อนผู้ใช้ยืนยัน; หลังยืนยันให้แสดงเวลาและเขตเวลา, สถานะ และครั้งถัดไป
- ปุ่มทดลองรันต้องสร้าง one-time task จริงและเห็น execution จาก worker
- การอนุมัติต้องแสดงเอกสารและข้อเสนอแก้ไขที่แน่นอน; ปฏิเสธ/หมดอายุ/ผู้ใช้ผิดต้องไม่เขียนเอกสาร
- อนุมัติแล้ว Backend ต้องตรวจ digest, version, document revision และสิทธิ์ซ้ำก่อนเขียน จากนั้นแสดงผลที่ verify แล้ว

## เกณฑ์รับงานร่วมกัน

1. Demo 01–03 ทำผ่านเส้นทาง LINE และบริการทดสอบจริงได้ โดยไม่กดปุ่มจำลองในหน้าเว็บ
2. Demo UI แยกโหมดจำลองกับโหมดจริงชัดเจน; ไม่มี mock data ในผลลัพธ์โหมดจริง
3. ค่าเริ่มต้นของ LINE agent อ่าน/บันทึกผ่าน API ได้และเป็นการเลือกโดยลูกค้า
4. ไม่มีข้อมูลลับใน browser storage, URL, logs หรือ error message; credential ส่งให้ Backend ผ่าน HTTPS และจัดเก็บตามแนวทางของระบบ
5. ทดสอบ tenant isolation, event deduplication, schedule pause/cancel และ approval rejection ผ่าน

## ขอบเขตที่ต้องเข้าใจตรงกัน

Prototype 7 วันกำหนด BYOK และให้ลูกค้าตั้งค่า LINE OA; จึงยังไม่ใช่ onboarding ที่ง่ายที่สุดสำหรับร้านเล็ก และไม่ใช่บริการรวมค่า AI/LINE OA กลาง หากต้องการความง่ายระดับร้านนมร้านข้าวจริง ต้องวางเป็นงานผลิตภัณฑ์ถัดไปโดยตัดสินใจเรื่องค่า AI, OAuth/การตั้ง LINE และการช่วยเหลือลูกค้าก่อน
