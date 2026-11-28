using System;
using System.Runtime.InteropServices;
using System.Windows.Forms;

namespace Warframe.Desktop
{
    /// <summary>
    /// 全局快捷键：WebView2 拿到焦点时 WinForms 收不到按键，所以用 IMessageFilter
    /// 在消息泵层面截获（只在本窗体是活动窗口时生效，且只吃我们自己处理的那几个键）。
    /// </summary>
    internal sealed class KeysPreview : IMessageFilter
    {
        private const int WM_KEYDOWN = 0x0100;

        private static KeysPreview _instance;

        private readonly MainForm _form;

        private KeysPreview(MainForm form)
        {
            _form = form;
        }

        public static void Install(MainForm form)
        {
            if (_instance != null) return;
            _instance = new KeysPreview(form);
            Application.AddMessageFilter(_instance);
        }

        public bool PreFilterMessage(ref Message m)
        {
            if (m.Msg != WM_KEYDOWN) return false;

            var form = _form;
            if (form == null || form.IsDisposed || !form.Visible) return false;
            if (Form.ActiveForm != form) return false;

            var key = (Keys)((int)m.WParam & (int)Keys.KeyCode);

            // C# 5（.NET Framework 4.x 自带的 csc）不支持 static using / 别名指令，
            // 所以这里写全名 Control.ModifierKeys。
            var modifiers = Control.ModifierKeys;
            var alt = (modifiers & Keys.Alt) != 0;
            var ctrl = (modifiers & Keys.Control) != 0;

            if (alt && key == Keys.Left) return Handle(form, "back");
            if (alt && key == Keys.Right) return Handle(form, "forward");
            if (alt && key == Keys.Home) return Handle(form, "home");

            if (key == Keys.F5) return Handle(form, "reload");
            if (key == Keys.F11) return Handle(form, "fullscreen");
            if (key == Keys.F12) return Handle(form, "devtools");

            if (ctrl && (key == Keys.Oemplus || key == Keys.Add)) return Handle(form, "zoom-in");
            if (ctrl && (key == Keys.OemMinus || key == Keys.Subtract)) return Handle(form, "zoom-out");
            if (ctrl && key == Keys.D0) return Handle(form, "zoom-reset");

            return false;
        }

        private static bool Handle(MainForm form, string action)
        {
            form.HandleShortcut(action);
            return true;
        }
    }
}
