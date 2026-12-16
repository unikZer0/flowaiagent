import { ErrorNotice } from "../../components/StateViews";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import { documentLink } from "../../services/documentLink";
import { ReplyText } from "../chat/ReplyText";

export function RoutineResult({ executionId }: { executionId: string }) {
  const result = useResource(() => flowApi.getExecution(executionId));
  if (result.loading) return <p role="status">กำลังโหลดผล…</p>;
  if (result.error) return <ErrorNotice message={result.error} onRetry={() => void result.reload()} />;
  const link = documentLink(result.data?.result?.url, result.data?.result_ref);
  return (
    <div className="stack">
      {result.data?.reply && <ReplyText text={result.data.reply} />}
      {link && <a href={link} target="_blank" rel="noreferrer">เปิดผลลัพธ์</a>}
      {!link && !result.data?.reply && <p className="muted">ไม่มีข้อความผลลัพธ์สำหรับรอบนี้</p>}
    </div>
  );
}
