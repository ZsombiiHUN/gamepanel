import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { authOptionsQuery } from "../api/queries";

/** What this panel calls itself (chosen in first-run setup or GAMEPANEL_NAME). */
export function usePanelName() {
  const { t } = useTranslation();
  const opts = useQuery(authOptionsQuery);
  return opts.data?.panel_name || t("authLayout.gamepanel");
}
