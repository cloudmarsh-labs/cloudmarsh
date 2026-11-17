import type { App } from 'vue';

import {
  Alert,
  AutoComplete,
  Avatar,
  Button,
  Card,
  Checkbox,
  ConfigProvider,
  DatePicker,
  Descriptions,
  Drawer,
  Dropdown,
  Empty,
  Form,
  Input,
  InputNumber,
  Layout,
  Menu,
  Modal,
  Pagination,
  Radio,
  Segmented,
  Select,
  Skeleton,
  Spin,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  Timeline,
} from 'ant-design-vue';

/**
 * Existing lakehouse pages still use the global Ant Design Vue component
 * registration style. Keep that bridge during the staged Vben migration so
 * each business surface can move independently into Vben routes.
 */
export function registerLegacyAntdv(app: App) {
  [
    Alert,
    AutoComplete,
    Avatar,
    Button,
    Card,
    Checkbox,
    ConfigProvider,
    DatePicker,
    Descriptions,
    Drawer,
    Dropdown,
    Empty,
    Form,
    Input,
    InputNumber,
    Layout,
    Menu,
    Modal,
    Pagination,
    Radio,
    Segmented,
    Select,
    Skeleton,
    Spin,
    Space,
    Switch,
    Table,
    Tabs,
    Tag,
    Timeline,
  ].forEach((component) => app.use(component));
}
