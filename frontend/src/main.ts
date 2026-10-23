import { createApp } from 'vue'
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
  Segmented,
  Select,
  Skeleton,
  Spin,
  Space,
  Switch,
  Table,
  Tabs,
  Tag
} from 'ant-design-vue'
import 'ant-design-vue/dist/reset.css'

import App from './App.vue'
import router from './router'
import './styles.css'

createApp(App)
  .use(Alert)
  .use(AutoComplete)
  .use(Avatar)
  .use(Button)
  .use(Card)
  .use(Checkbox)
  .use(ConfigProvider)
  .use(DatePicker)
  .use(Descriptions)
  .use(Drawer)
  .use(Dropdown)
  .use(Empty)
  .use(Form)
  .use(Input)
  .use(InputNumber)
  .use(Layout)
  .use(Menu)
  .use(Modal)
  .use(Pagination)
  .use(Segmented)
  .use(Select)
  .use(Skeleton)
  .use(Spin)
  .use(Space)
  .use(Switch)
  .use(Table)
  .use(Tabs)
  .use(Tag)
  .use(router)
  .mount('#app')
