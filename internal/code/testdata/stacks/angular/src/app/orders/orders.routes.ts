import { RouterModule, Routes } from '@angular/router';
import { OrdersComponent } from './orders.component';

export const ORDERS_ROUTES: Routes = [
  { path: '', component: OrdersComponent },
  {
    path: ':id',
    loadComponent: () => import('./order.component').then(m => m.OrderComponent),
  },
];

export const OrdersRoutingModule = RouterModule.forChild(ORDERS_ROUTES);
